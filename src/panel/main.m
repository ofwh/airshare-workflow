#import <Cocoa/Cocoa.h>
#import <sys/file.h>
#import <unistd.h>

@interface TransferPanel : NSPanel
@end

@implementation TransferPanel
- (BOOL)canBecomeKeyWindow { return NO; }
- (BOOL)canBecomeMainWindow { return NO; }
@end

@interface TransferBar : NSView
@property(nonatomic) double fraction;
@end

@implementation TransferBar
- (void)drawRect:(NSRect)dirtyRect {
    NSRect track = self.bounds;
    [[NSColor.labelColor colorWithAlphaComponent:0.13] setFill];
    [[NSBezierPath bezierPathWithRoundedRect:track xRadius:3 yRadius:3] fill];
    if (self.fraction <= 0) return;
    track.size.width *= MIN(1, self.fraction);
    [[NSColor colorWithSRGBRed:0.32 green:0.36 blue:0.91 alpha:1] setFill];
    [[NSBezierPath bezierPathWithRoundedRect:track xRadius:3 yRadius:3] fill];
}
@end

static NSTextField *label(NSRect frame, CGFloat size, NSFontWeight weight) {
    NSTextField *field = [NSTextField labelWithString:@""];
    field.frame = frame;
    field.font = [NSFont systemFontOfSize:size weight:weight];
    field.lineBreakMode = NSLineBreakByTruncatingMiddle;
    field.maximumNumberOfLines = 1;
    return field;
}

// Reserve a separate position for simultaneous transfers until the process exits.
static int reserveSlot(int count) {
    for (int i = 0; i < count; ++i) {
        NSString *file = [NSTemporaryDirectory() stringByAppendingPathComponent:
            [NSString stringWithFormat:@"com.github.ofwh.air-share-%d.lock", i]];
        int fd = open(file.fileSystemRepresentation, O_CREAT | O_RDWR | O_NOFOLLOW, 0600);
        if (fd < 0) continue;
        if (flock(fd, LOCK_EX | LOCK_NB) == 0) return i;
        close(fd);
    }
    return -1;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        NSScreen *screen = NSScreen.mainScreen;
        NSRect area = screen.visibleFrame;
        int slot = reserveSlot((int)(NSHeight(area) / 102));
        if (slot < 0) return 0;
        CGFloat width = MIN(368, NSWidth(area) - 32);
        NSRect frame = NSMakeRect(NSMaxX(area) - width - 16, NSMaxY(area) - 100 - 96 * slot, width, 84);
        TransferPanel *panel = [[TransferPanel alloc] initWithContentRect:frame
            styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
            backing:NSBackingStoreBuffered defer:NO];
        panel.opaque = NO;
        panel.backgroundColor = NSColor.clearColor;
        panel.hasShadow = YES;
        panel.ignoresMouseEvents = YES;
        panel.hidesOnDeactivate = NO;
        panel.level = NSFloatingWindowLevel;
        panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
            NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorIgnoresCycle;

        NSVisualEffectView *card = [[NSVisualEffectView alloc] initWithFrame:NSMakeRect(0,0,width,84)];
        card.material = NSVisualEffectMaterialPopover;
        card.state = NSVisualEffectStateActive;
        card.blendingMode = NSVisualEffectBlendingModeBehindWindow;
        card.wantsLayer = YES;
        card.layer.cornerRadius = 17;
        card.layer.masksToBounds = YES;
        panel.contentView = card;
        NSImageView *icon = [[NSImageView alloc] initWithFrame:NSMakeRect(13,20,44,44)];
        icon.imageScaling = NSImageScaleProportionallyUpOrDown;
        [card addSubview:icon];
        NSTextField *heading = label(NSMakeRect(68,49,width-134,20),14,NSFontWeightSemibold);
        NSTextField *percent = label(NSMakeRect(width-62,49,46,20),13,NSFontWeightMedium);
        percent.alignment = NSTextAlignmentRight;
        NSTextField *detail = label(NSMakeRect(68,12,width-84,17),12,NSFontWeightRegular);
        detail.textColor = [NSColor.labelColor colorWithAlphaComponent:0.74];
        [card addSubview:heading];
        [card addSubview:percent];
        [card addSubview:detail];
        TransferBar *bar = [[TransferBar alloc] initWithFrame:NSMakeRect(68,38,width-84,6)];
        [card addSubview:bar];

        // Fade out while the pointer is over the card. Clicks always pass through.
        [NSTimer scheduledTimerWithTimeInterval:0.12 repeats:YES block:^(NSTimer *timer) {
            panel.alphaValue = NSPointInRect(NSEvent.mouseLocation, frame) ? 0.08 : 1;
        }];
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
            char *line = NULL;
            size_t cap = 0;
            ssize_t n;
            while ((n = getline(&line, &cap, stdin)) > 0) {
                @autoreleasepool {
                    NSData *data = [NSData dataWithBytes:line length:(NSUInteger)n];
                    NSDictionary *msg = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
                    if (![msg isKindOfClass:NSDictionary.class]) continue;
                    dispatch_async(dispatch_get_main_queue(), ^{
                        if (!icon.image) {
                            NSString *path = [msg[@"upload"] boolValue] ? @"icons/upload.png" : @"icons/download.png";
                            icon.image = [[NSImage alloc] initWithContentsOfFile:path];
                        }
                        heading.stringValue = msg[@"title"];
                        detail.stringValue = msg[@"detail"];
                        double fraction = [msg[@"fraction"] doubleValue];
                        percent.stringValue = fraction < 0 ? @"" :
                            [NSString stringWithFormat:@"%d%%", (int)(fraction * 100)];
                        bar.hidden = fraction < 0;
                        bar.fraction = fraction;
                        bar.needsDisplay = YES;
                        if (!panel.visible) [panel orderFrontRegardless];
                    });
                }
            }
            free(line);
            dispatch_async(dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
        });
        [NSApp run];
    }
    return 0;
}
