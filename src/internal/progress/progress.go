// Package progress publishes transfer snapshots for a nonactivating macOS panel.
package progress

import (
	"encoding/json"
	"fmt"
	"github.com/ofwh/air-share/src/internal/locale"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const bundle = "com.github.ofwh.air-share"

type Tracker struct {
	mu          sync.Mutex
	label, name string
	current     *counter
	stop, done  chan struct{}
}

type counter struct {
	io.ReadCloser
	bytes atomic.Int64
	total int64
	start time.Time
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.bytes.Add(int64(n))
	return n, err
}

func NotifyStart(command string) {
	if runtime.GOOS != "darwin" || os.Getenv("alfred_workflow_bundleid") != bundle || os.Getenv("AIR_SHARE_PROGRESS_PANEL") == "1" {
		return
	}
	var message string
	switch command {
	case "share":
		message = locale.Text("Sharing content…")
	case "get":
		message = locale.Text("Downloading files…")
	default:
		return
	}
	const script = `on run argv
  tell application id "com.runningwithcrayons.Alfred" to run trigger "transfer-start" in workflow "` + bundle + `" with argument (item 1 of argv)
end run`
	// A notification failure must not interrupt the transfer.
	_ = exec.Command("/usr/bin/osascript", "-e", script, message).Run()
}

func Start(label string) *Tracker {
	if os.Getenv("AIR_SHARE_PROGRESS_PANEL") != "1" || runtime.GOOS != "darwin" || os.Getenv("alfred_workflow_bundleid") != bundle || !strings.HasPrefix(os.Getenv("alfred_version"), "6.") {
		return nil
	}
	t := &Tracker{label: label, stop: make(chan struct{}), done: make(chan struct{})}
	go t.publish()
	return t
}

func (t *Tracker) Close() {
	if t == nil {
		return
	}
	close(t.stop)
	<-t.done
}

func (t *Tracker) Name(name string) {
	if t == nil {
		return
	}
	if name == "" {
		name = locale.Text("text")
	}
	t.mu.Lock()
	t.name = name
	t.mu.Unlock()
}

// Count HTTP body reads after signing. Each retry starts a new counter.
func (t *Tracker) monitor(body io.ReadCloser, total int64) io.ReadCloser {
	c := &counter{ReadCloser: body, total: total, start: time.Now()}
	t.mu.Lock()
	t.current = c
	t.mu.Unlock()
	return c
}

type Client interface {
	Do(*http.Request) (*http.Response, error)
}
type client struct {
	Client
	tracker *Tracker
}

func (t *Tracker) Wrap(base Client) Client {
	if t == nil {
		return base
	}
	return client{base, t}
}

func (c client) Do(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPut && req.Body != nil {
		req = req.Clone(req.Context())
		req.Body = c.tracker.monitor(req.Body, req.ContentLength)
	}
	res, err := c.Client.Do(req)
	if err == nil && req.Method == http.MethodGet && res.StatusCode == http.StatusOK {
		res.Body = c.tracker.monitor(res.Body, res.ContentLength)
	}
	return res, err
}

func size(n int64) string {
	for _, u := range []struct {
		scale int64
		unit  string
	}{{1e9, "GB"}, {1e6, "MB"}, {1e3, "KB"}} {
		if n >= u.scale {
			return fmt.Sprintf("%.1f %s", float64(n)/float64(u.scale), u.unit)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func (t *Tracker) snapshot() []byte {
	t.mu.Lock()
	c, title := t.current, strings.TrimSpace(locale.Text(t.label)+" "+t.name)
	t.mu.Unlock()
	detail := locale.Text("Preparing transfer…")
	fraction := -1.0
	if c != nil {
		n := c.bytes.Load()
		speed := size(int64(float64(n)/max(time.Since(c.start).Seconds(), 0.001))) + "/s"
		detail = size(n) + "  ·  " + speed
		if c.total > 0 {
			fraction = min(1, float64(n)/float64(c.total))
			detail = locale.Format("%s of %s  ·  %s", size(n), size(c.total), speed)
			if n >= c.total {
				detail = locale.Text("Finishing…") + "  ·  " + size(c.total)
			}
		}
	}
	data, _ := json.Marshal(map[string]any{
		"title": title, "fraction": fraction, "detail": detail, "upload": t.label == "Uploading",
	})
	return append(data, '\n')
}

func (t *Tracker) publish() {
	defer close(t.done)
	select {
	case <-t.stop:
		return
	case <-time.After(time.Second):
	}
	// No clipboard data or S3 credentials are sent to the display process.
	cmd := exec.Command("./air-share-panel")
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.TempDir()}
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	defer pipe.Close()
	if cmd.Start() != nil {
		return
	}
	go cmd.Wait()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err = pipe.Write(t.snapshot()); err != nil {
			return
		}
		select {
		case <-t.stop:
			return
		case <-ticker.C:
		}
	}
}
