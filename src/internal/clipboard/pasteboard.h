#include <stdbool.h>
#include <stddef.h>

typedef struct {
    void *bytes;
    size_t length;
    const char *extension;
    const char *errorMessage;
    bool file;
} ClipboardResult;

ClipboardResult readPasteboard(void);
