package clipboard

/*
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "pasteboard.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"time"
)

func Read() (Content, error) {
	result := C.readPasteboard()
	defer C.free(result.bytes)
	if result.errorMessage != nil {
		return Content{}, errors.New(C.GoString(result.errorMessage))
	}
	if result.file {
		var paths []string
		err := json.Unmarshal(C.GoBytes(result.bytes, C.int(result.length)), &paths)
		return Content{Paths: paths}, err
	}
	content := Content{Data: C.GoBytes(result.bytes, C.int(result.length))}
	if result.extension != nil {
		content.Name = "Clipboard-" + time.Now().Format("20060102-150405") + "." + C.GoString(result.extension)
	}
	return content, nil
}
