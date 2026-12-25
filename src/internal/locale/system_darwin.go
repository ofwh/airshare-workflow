package locale

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
static int prefersChinese(void) {
    CFArrayRef languages = CFLocaleCopyPreferredLanguages();
    if (!languages) return 0;
    int zh = 0;
    if (CFArrayGetCount(languages)) {
        CFStringRef first = CFArrayGetValueAtIndex(languages, 0);
        zh = CFStringHasPrefix(first, CFSTR("zh-")) || CFEqual(first, CFSTR("zh"));
    }
    CFRelease(languages);
    return zh;
}
*/
import "C"

func systemChinese() bool { return C.prefersChinese() != 0 }
