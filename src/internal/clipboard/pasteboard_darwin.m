#import <AppKit/AppKit.h>
#import "pasteboard.h"

static ClipboardResult failure(const char *message) {
    return (ClipboardResult){ .errorMessage = message };
}

static ClipboardResult copyData(NSData *data, const char *extension) {
    if (!data.length) return failure("The clipboard contains no readable text or image");
    if (data.length > INT_MAX) return failure("The clipboard is too large. Send the original file instead");
    void *bytes = malloc(data.length);
    if (!bytes) return failure("Not enough memory to read the clipboard");
    memcpy(bytes, data.bytes, data.length);
    return (ClipboardResult){ .bytes = bytes, .length = data.length, .extension = extension };
}

static ClipboardResult readContent(NSPasteboard *board) {
    // Finder also publishes a text name and sometimes a preview. Only an
    // explicit file representation is allowed to open a local path.
    NSArray *items = board.pasteboardItems;
    NSArray *paths = [board propertyListForType:@"NSFilenamesPboardType"];
    if (![paths isKindOfClass:NSArray.class]) paths = nil;
    if ([board.types containsObject:NSPasteboardTypeFileURL] && paths.count < items.count) {
        NSMutableArray *urls = [NSMutableArray array];
        for (NSPasteboardItem *item in items) {
            NSString *value = [item stringForType:NSPasteboardTypeFileURL];
            NSURL *url = value.length ? [NSURL URLWithString:value] : nil;
            if (!url.isFileURL || !url.path) return failure("Copy files without mixing other clipboard items");
            [urls addObject:url.path];
        }
        paths = urls;
    }
    if (paths.count) {
        if (items.count > paths.count) return failure("Copy files without mixing other clipboard items");
        for (NSString *path in paths) {
            if (![path isKindOfClass:NSString.class] || !path.isAbsolutePath)
                return failure("Cannot read the copied file. Copy it again in Finder");
        }
        NSData *json = [NSJSONSerialization dataWithJSONObject:paths options:0 error:nil];
        if (!json) return failure("Cannot read the copied file path");
        ClipboardResult result = copyData(json, NULL);
        result.file = true;
        return result;
    }
    if (items.count > 1) return failure("Copy files without mixing other clipboard items");

    // Keep encoded images intact, including animated GIFs. macOS screenshots
    // and app selections may only be available as a TIFF or bitmap.
    const struct { NSString *type; const char *suffix; } formats[] = {
        {@"com.compuserve.gif", "gif"}, {@"org.webmproject.webp", "webp"},
        {@"public.heic", "heic"}, {@"public.heif", "heif"}, {@"public.avif", "avif"},
        {@"public.jpeg", "jpg"}, {NSPasteboardTypePNG, "png"}
    };
    for (size_t i = 0; i < sizeof(formats) / sizeof(formats[0]); ++i) {
        if (![board.types containsObject:formats[i].type]) continue;
        NSData *data = [board dataForType:formats[i].type];
        if (data.length) return copyData(data, formats[i].suffix);
    }
    if ([board.types containsObject:NSPasteboardTypeTIFF] ||
        [board availableTypeFromArray:NSImage.imageTypes]) {
        NSImage *image = [[[NSImage alloc] initWithPasteboard:board] autorelease];
        NSData *tiff = image.TIFFRepresentation;
        NSBitmapImageRep *bitmap = tiff ? [NSBitmapImageRep imageRepWithData:tiff] : nil;
        NSData *png = [bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        if (!png.length) return failure("Cannot convert the clipboard image to PNG");
        return copyData(png, "png");
    }
    NSString *text = [board stringForType:NSPasteboardTypeString];
    if (!text.length) return failure("Clipboard is empty");
    return copyData([text dataUsingEncoding:NSUTF8StringEncoding], NULL);
}

ClipboardResult readPasteboard(void) {
    @autoreleasepool {
        NSPasteboard *board = NSPasteboard.generalPasteboard;
        NSInteger generation = board.changeCount;
        ClipboardResult result = readContent(board);
        if (generation != board.changeCount) {
            free(result.bytes);
            return failure("The clipboard changed. Try sending again");
        }
        return result;
    }
}
