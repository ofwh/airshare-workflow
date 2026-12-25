//go:build !darwin || !cgo

package clipboard

import (
	"errors"

	"github.com/ofwh/air-share/src/internal/transfer"
)

func Read() (Content, error) {
	data, err := readText()
	return Content{Data: data}, err
}

func readText() ([]byte, error) {
	cmd := command(false)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, err := transfer.Text(pipe)
	pipe.Close()
	waitErr := cmd.Wait()
	if err != nil {
		return nil, err
	}
	if waitErr != nil {
		return nil, waitErr
	}
	if len(data) == 0 {
		return nil, errors.New("The clipboard contains no text")
	}
	return data, nil
}
