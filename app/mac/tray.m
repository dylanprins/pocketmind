// The Mac starter of Pocketmind: a small icon in the menu bar.
// It starts the program (bin/pocketmind-mac beside the app), offers "Open" and "Quit", and goes
// away when the program is quit from its page.
// Build: clang -O2 -fobjc-arc -mmacosx-version-min=13.0 -arch arm64 -framework Cocoa \
//        -o ../../Pocketmind.app/Contents/MacOS/Pocketmind tray.m
#import <Cocoa/Cocoa.h>

// The outline of the pocket in the mark, on its 64 x 64 grid (y runs down).
static NSBezierPath *pocketPath(void) {
    NSBezierPath *p = [NSBezierPath bezierPath];
    [p moveToPoint:NSMakePoint(8, 8)]; [p lineToPoint:NSMakePoint(16, 8)]; [p lineToPoint:NSMakePoint(16, 20)];
    for (int i = 0; i <= 40; i++) { double a = M_PI * (1 - i / 40.0); [p lineToPoint:NSMakePoint(32 + 16 * cos(a), 20 + 16 * sin(a))]; }
    [p lineToPoint:NSMakePoint(48, 8)]; [p lineToPoint:NSMakePoint(56, 8)]; [p lineToPoint:NSMakePoint(56, 32)];
    for (int i = 0; i <= 40; i++) { double a = M_PI * i / 40.0; [p lineToPoint:NSMakePoint(32 + 24 * cos(a), 32 + 24 * sin(a))]; }
    [p closePath];
    return p;
}

// ---- The figures at the top of the menu ----
// Orange belongs to the model: the ball (is it running?), how full its context is and its share of the
// memory. The computer itself is grey.
// The ball in the mark is the state: no ball = off, ring above the pocket = loading,
// ball at rest = ready, ball breathing = writing an answer.

// While a menu is open the run loop is in its tracking mode; timers and answers must work there too.
#define MENU_MODES @[NSRunLoopCommonModes, NSEventTrackingRunLoopMode]

static const CGFloat kWidth = 292, kHeight = 231, kPad = 14;
static const int kHistory = 40;  // values in a full graph (2 minutes)
typedef NS_ENUM(int, Bar) { BarContext, BarModel, BarMemory, BarCount };

@interface StatsView : NSView
@property (nonatomic) NSDictionary *stats;  // the answer of /api/stats; nil = no answer
@property (nonatomic) BOOL live;            // the menu is open: bars glide and the ball breathes
@end

@implementation StatsView {
    double _shown[BarCount], _target[BarCount];  // bar lengths, 0 to 1
    double _phase;                               // of the breathing ball
    NSTimer *_ticker;
}

- (BOOL)isFlipped { return YES; }

// Reading the answer. Anything missing or of the wrong kind counts as empty.
- (id)value:(NSString *)path {
    id v = self.stats;
    for (NSString *k in [path componentsSeparatedByString:@"."]) v = [v isKindOfClass:NSDictionary.class] ? v[k] : nil;
    return v;
}
- (double)num:(NSString *)path { id v = [self value:path]; return [v isKindOfClass:NSNumber.class] ? [v doubleValue] : 0; }
- (NSString *)str:(NSString *)path { id v = [self value:path]; return [v isKindOfClass:NSString.class] ? v : @""; }
- (BOOL)loading { return [[self str:@"model.state"] isEqual:@"loading"]; }
- (BOOL)hasModel { return self.loading || [[self str:@"model.state"] isEqual:@"ready"]; }
- (BOOL)busy { return self.hasModel && !self.loading && [self num:@"busy"] != 0; }
- (BOOL)hasGPU { return !self.stats || ([self value:@"gpu.percent"] && [self num:@"gpu.percent"] >= 0); }

- (void)setStats:(NSDictionary *)stats {
    _stats = stats;
    double total = MAX([self num:@"memory.totalGB"], 1), used = [self num:@"memory.usedGB"];
    _target[BarContext] = [self num:@"context.percent"] / 100;
    _target[BarMemory] = used / total;
    _target[BarModel] = self.hasModel ? MIN([self num:@"model.memoryGB"], used) / total : 0;
    for (int i = 0; i < BarCount; i++) _target[i] = MAX(0, MIN(1, _target[i]));
    self.accessibilityLabel = [self spoken];
    [self animate];
}
- (void)setLive:(BOOL)live { _live = live; [self animate]; }

// Moves the bars to their new length. Runs only while the menu is open and something moves.
- (void)animate {
    BOOL still = !self.live || NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion;
    self.needsDisplay = YES;
    if (still) { [_ticker invalidate]; _ticker = nil; _phase = 0; memcpy(_shown, _target, sizeof _shown); return; }
    if (_ticker) return;
    __weak StatsView *me = self;
    _ticker = [NSTimer timerWithTimeInterval:1 / 30.0 repeats:YES block:^(NSTimer *t) { if (me) [me tick]; else [t invalidate]; }];
    for (NSRunLoopMode m in MENU_MODES) [NSRunLoop.mainRunLoop addTimer:_ticker forMode:m];
}
- (void)tick {
    BOOL moving = self.busy || self.loading;
    _phase = moving ? _phase + 1 / 30.0 : 0;
    for (int i = 0; i < BarCount; i++) {
        double d = _target[i] - _shown[i];
        if (fabs(d) < 0.001) _shown[i] = _target[i]; else { _shown[i] += d * 0.18; moving = YES; }
    }
    if (!moving) { [_ticker invalidate]; _ticker = nil; }
    self.needsDisplay = YES;
}

// Words and numbers
- (NSString *)percent:(double)p { return [NSString stringWithFormat:p > 0 && p < 9.95 ? @"%.1f" : @"%.0f", p]; }
- (NSString *)tokens:(double)n per:(double)k {
    if (n < k) return [NSString stringWithFormat:@"%.0f", n];
    double v = n / k;
    return [NSString stringWithFormat:v < 99.95 && fabs(v - round(v)) >= 0.05 ? @"%.1fK" : @"%.0fK", v];
}
- (NSString *)contextText {
    double size = [self num:@"context.size"], k = fmod(size, 1024) == 0 ? 1024 : 1000;
    return size > 0 ? [NSString stringWithFormat:@"%@ of %@ tokens", [self tokens:[self num:@"context.used"] per:k], [self tokens:size per:k]] : @"";
}
- (NSString *)modelTitle { NSString *t = [self str:@"model.title"]; return t.length ? t : [self str:@"model.name"]; }
- (NSString *)stateText {
    NSMutableArray *a = [NSMutableArray arrayWithObject:self.loading ? @"Loading" : self.busy ? @"Answering" : @"Ready"];
    if ([self str:@"model.engineTitle"].length) [a addObject:[self str:@"model.engineTitle"]];
    if ([[self str:@"mode"] isEqual:@"offline"]) [a addObject:@"Offline"];
    return [a componentsJoinedByString:@" \u00b7 "];
}
- (NSString *)spoken {  // for VoiceOver
    if (!self.stats) return @"Waiting for Pocketmind";
    NSString *model = self.hasModel ? [NSString stringWithFormat:@"%@, %@. Context %@ percent full. %.1f tokens a second.", [self modelTitle],
        [self stateText], [self percent:[self num:@"context.percent"]], [self num:@"speed.tokensPerSecond"]] : @"No model running.";
    return [NSString stringWithFormat:@"%@ Processor %.0f percent. Memory %.0f percent.", model, [self num:@"cpu.percent"], [self num:@"memory.percent"]];
}
- (BOOL)isAccessibilityElement { return YES; }
- (NSAccessibilityRole)accessibilityRole { return NSAccessibilityStaticTextRole; }

// Drawing. Text is placed by its baseline, so different sizes line up. align: 0 left, 1 right, 2 centre.
- (CGFloat)text:(NSString *)s x:(CGFloat)x base:(CGFloat)y font:(NSFont *)f color:(NSColor *)c align:(int)align max:(CGFloat)max {
    NSMutableParagraphStyle *ps = [NSMutableParagraphStyle new];
    ps.lineBreakMode = NSLineBreakByTruncatingTail;
    NSDictionary *a = @{NSFontAttributeName: f, NSForegroundColorAttributeName: c, NSParagraphStyleAttributeName: ps};
    CGFloat w = MIN(ceil([s sizeWithAttributes:a].width), max);
    if (align) x -= align == 1 ? w : w / 2;
    [s drawWithRect:NSMakeRect(x, y, w + 1, 0) options:0 attributes:a context:nil];
    return w;
}
- (NSColor *)grey:(CGFloat)alpha { return [NSColor.labelColor colorWithAlphaComponent:alpha]; }
- (NSColor *)orange { return [NSColor colorWithSRGBRed:1 green:0x5a / 255.0 blue:0x36 / 255.0 alpha:1]; }

- (void)capsule:(NSRect)r color:(NSColor *)c {
    [c setFill];
    [[NSBezierPath bezierPathWithRoundedRect:r xRadius:r.size.height / 2 yRadius:r.size.height / 2] fill];
}
// A length on a track. It is never shorter than a ball, so a small amount can still be seen.
- (void)bar:(NSRect)r part:(double)v color:(NSColor *)c {
    if (v <= 0) return;
    r.size.width = MAX(r.size.height, r.size.width * v);
    [self capsule:r color:c];
}
// A dot and what it stands for. Gives back where the next one can start.
- (CGFloat)key:(NSString *)s x:(CGFloat)x base:(CGFloat)y color:(NSColor *)c font:(NSFont *)f {
    [self capsule:NSMakeRect(x, y - 7, 6, 6) color:c];
    return x + 10 + [self text:s x:x + 10 base:y font:f color:NSColor.secondaryLabelColor align:0 max:110] + 12;
}

// The last 2 minutes, 0 to 100 percent, newest at the right edge. A short history starts further right;
// unknown values (-1) leave a gap.
- (void)graph:(NSString *)path in:(NSRect)r color:(NSColor *)c {
    NSBezierPath *box = [NSBezierPath bezierPathWithRoundedRect:r xRadius:5 yRadius:5];
    [[self grey:0.07] setFill]; [box fill];
    NSArray *all = [self value:path];
    if (![all isKindOfClass:NSArray.class] || !all.count) return;
    if ((int)all.count > kHistory) all = [all subarrayWithRange:NSMakeRange(all.count - kHistory, kHistory)];
    NSRect in = NSInsetRect(r, 0, 4);
    in.size.width -= 5;  // room for the ball at the end
    CGFloat step = in.size.width / (kHistory - 1), floor = NSMaxY(r);
    [NSGraphicsContext saveGraphicsState];
    [box addClip];
    NSBezierPath *line = nil;
    NSPoint first = NSZeroPoint, last = NSZeroPoint;
    BOOL known = NO;
    for (NSUInteger i = 0; i <= all.count; i++) {  // one step past the end closes the last piece
        id v = i < all.count ? all[i] : nil;
        known = [v isKindOfClass:NSNumber.class] && [v doubleValue] >= 0;
        if (known) {
            last = NSMakePoint(NSMaxX(in) - step * (all.count - 1 - i), NSMaxY(in) - in.size.height * MIN([v doubleValue], 100) / 100);
            if (line) [line lineToPoint:last]; else { line = [NSBezierPath bezierPath]; first = last; [line moveToPoint:last]; }
            if (i + 1 < all.count) continue;
        }
        if (line && first.x < last.x) {
            NSBezierPath *area = [line copy];
            CGFloat end = known ? NSMaxX(r) : last.x;  // under the newest value the fill runs on to the edge
            [area lineToPoint:NSMakePoint(end, last.y)]; [area lineToPoint:NSMakePoint(end, floor)]; [area lineToPoint:NSMakePoint(first.x, floor)]; [area closePath];
            NSGradient *g = [[NSGradient alloc] initWithStartingColor:[c colorWithAlphaComponent:0.34] endingColor:[c colorWithAlphaComponent:0.06]];
            [NSGraphicsContext saveGraphicsState];
            [area addClip]; [g drawFromPoint:NSMakePoint(0, NSMinY(in)) toPoint:NSMakePoint(0, floor) options:0];
            [NSGraphicsContext restoreGraphicsState];
            line.lineWidth = 1.5; line.lineJoinStyle = NSLineJoinStyleRound; line.lineCapStyle = NSLineCapStyleRound;
            [c setStroke]; [line stroke];
        }
        line = nil;
        if (known) break;
    }
    if (known) [self capsule:NSMakeRect(last.x - 2.5, last.y - 2.5, 5, 5) color:NSColor.labelColor];  // now
    [NSGraphicsContext restoreGraphicsState];
}

- (void)markAt:(NSPoint)at size:(CGFloat)size {
    [NSGraphicsContext saveGraphicsState];
    NSAffineTransform *t = [NSAffineTransform transform];
    [t translateXBy:at.x yBy:at.y]; [t scaleBy:size / 64]; [t concat];
    [(self.hasModel ? NSColor.labelColor : NSColor.tertiaryLabelColor) setFill];
    [pocketPath() fill];
    double wave = (1 - cos(_phase * 2 * M_PI / 2.4)) / 2;  // 0 to 1 and back in 2.4 seconds, as on the page
    NSColor *ball = [[self orange] colorWithAlphaComponent:self.busy ? 1 - 0.65 * wave : 1];
    if (self.loading) {
        NSBezierPath *ring = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(23, -1 + 8 * wave, 18, 18)];
        ring.lineWidth = 6; [ball setStroke]; [ring stroke];
    } else if (self.hasModel) {
        [ball setFill]; [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(20, 8, 24, 24)] fill];
    }
    [NSGraphicsContext restoreGraphicsState];
}

- (void)drawRect:(NSRect)dirty {
    CGFloat right = self.bounds.size.width - kPad, mid = self.bounds.size.width / 2;
    NSColor *ink = NSColor.labelColor, *quiet = NSColor.secondaryLabelColor;
    NSFont *small = [NSFont monospacedDigitSystemFontOfSize:11 weight:NSFontWeightRegular];
    NSFont *title = [NSFont systemFontOfSize:13 weight:NSFontWeightSemibold];
    NSFont *figure = [NSFont monospacedDigitSystemFontOfSize:17 weight:NSFontWeightSemibold];

    if (self.hasModel) {
        // Who is running, and how fast
        double speed = [self num:@"speed.tokensPerSecond"];
        CGFloat nameEnd = right;
        if (speed > 0) {
            CGFloat a = [self text:[NSString stringWithFormat:speed < 99.95 ? @"%.1f" : @"%.0f", speed] x:right base:22 font:figure color:ink align:1 max:80];
            CGFloat b = [self text:@"tokens/s" x:right base:37 font:small color:quiet align:1 max:80];
            nameEnd = right - MAX(a, b) - 12;
        }
        [self markAt:NSMakePoint(kPad - 3, 9) size:30];
        [self text:[self modelTitle] x:kPad + 34 base:21 font:title color:ink align:0 max:nameEnd - kPad - 34];
        [self text:[self stateText] x:kPad + 34 base:37 font:small color:quiet align:0 max:nameEnd - kPad - 34];

        // How full the context is
        CGFloat w = [self text:[self percent:[self num:@"context.percent"]] x:kPad - 1 base:80
            font:[NSFont monospacedDigitSystemFontOfSize:30 weight:NSFontWeightSemibold] color:ink align:0 max:120];
        [self text:@"% of context" x:kPad + w + 2 base:80 font:small color:quiet align:0 max:100];
        [self text:[self contextText] x:right base:80 font:small color:quiet align:1 max:130];
        NSRect track = NSMakeRect(kPad, 90, right - kPad, 8);
        [self capsule:track color:[self grey:0.12]];
        [self bar:track part:_shown[BarContext] color:[self orange]];
    } else {
        // An empty pocket. It fills the same space, so the menu does not jump when a model starts.
        [self markAt:NSMakePoint(mid - 21, 8) size:42];
        [self text:self.stats ? @"No model running" : @"Waiting for Pocketmind" x:mid base:71 font:title color:ink align:2 max:260];
        [self text:self.stats ? @"Open Pocketmind to start one" : @"The figures appear when it answers" x:mid base:88 font:small color:quiet align:2 max:260];
    }

    // The computer, over the last 2 minutes
    NSArray *names = self.hasGPU ? @[@"Processor", @"Graphics", @"Memory"] : @[@"Processor", @"Memory"];
    NSArray *keys = self.hasGPU ? @[@"cpu", @"gpu", @"memory"] : @[@"cpu", @"memory"];
    CGFloat gap = 10, wide = (right - kPad - gap * (keys.count - 1)) / keys.count;
    for (NSUInteger i = 0; i < keys.count; i++) {
        CGFloat x = kPad + i * (wide + gap);
        [self text:names[i] x:x base:125 font:small color:quiet align:0 max:wide];
        double now = [self num:[keys[i] stringByAppendingString:@".percent"]];
        CGFloat w = [self text:self.stats ? [NSString stringWithFormat:@"%.0f", now] : @"\u2013" x:x base:144 font:figure color:ink align:0 max:wide];
        if (self.stats) [self text:@"%" x:x + w + 1 base:144 font:small color:quiet align:0 max:20];
        [self graph:[@"history." stringByAppendingString:keys[i]] in:NSMakeRect(x, 151, wide, 34) color:[self grey:0.75]];
    }

    // What fills the memory
    NSRect track = NSMakeRect(kPad, 197, right - kPad, 8);
    BOOL split = _shown[BarModel] > 0;
    [self capsule:track color:[self grey:0.12]];
    [self bar:track part:_shown[BarMemory] color:[self grey:0.45]];
    if (split) [self bar:track part:_shown[BarModel] color:[self orange]];
    double total = [self num:@"memory.totalGB"], used = [self num:@"memory.usedGB"], model = MIN([self num:@"model.memoryGB"], used);
    if (total <= 0) return;
    CGFloat x = kPad;
    if (split) x = [self key:[NSString stringWithFormat:@"Model %.1f GB", model] x:x base:222 color:[self orange] font:small];
    [self key:[NSString stringWithFormat:split ? @"Other %.1f GB" : @"In use %.1f GB", split ? used - model : used] x:x base:222 color:[self grey:0.45] font:small];
    [self text:[NSString stringWithFormat:@"%.1f GB free", MAX(0, total - used)] x:right base:222 font:small color:quiet align:1 max:90];
}
@end

// --render OUT.png [light|dark] [off|loading|ready|busy]: draws the figures with sample data into a
// picture and shows nothing on the screen. For looking at the design. More words: "short" = only 3
// values of history, "nogpu" = graphics unknown, "none" = no answer from the program.
static int renderSample(NSArray<NSString *> *args) {
    if (args.count < 3) { fprintf(stderr, "usage: --render OUT.png [light|dark] [off|loading|ready|busy]\n"); return 2; }
    BOOL (^has)(NSString *) = ^BOOL(NSString *w) { return [args containsObject:w]; };
    BOOL dark = has(@"dark"), off = has(@"off"), loading = has(@"loading"), busy = has(@"busy"), nogpu = has(@"nogpu");
    NSMutableArray *cpu = [NSMutableArray new], *gpu = [NSMutableArray new], *mem = [NSMutableArray new];
    for (int i = has(@"short") ? 37 : 0; i < 40; i++) {
        BOOL work = !off && !loading && ((i > 8 && i < 17) || (busy && i > 26));  // while an answer was written
        [cpu addObject:@(i == 39 ? (busy ? 31 : 9) : (work ? 28 : 11) + 5 * sin(i * 1.7) + 4 * sin(i * 0.6))];
        [gpu addObject:@(nogpu ? -1 : work ? 93 + 3 * sin(i * 2.1) : 0)];
        [mem addObject:@(off ? 21 : loading ? 24 + MAX(0, i - 20) * 1.8 : 88 - (i < 5 ? 3 : 0))];
    }
    double used = off ? 6.6 : loading ? 18.6 : 28.3;
    StatsView *v = [[StatsView alloc] initWithFrame:NSMakeRect(0, 0, kWidth, kHeight)];
    v.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
    v.stats = has(@"none") ? nil : @{
        @"busy": @(busy), @"mode": busy ? @"offline" : @"normal",
        @"context": off || loading ? @{@"percent": @0, @"size": off ? @0 : @65536, @"used": @0} : busy ? @{@"percent": @37.8, @"size": @65536, @"used": @24780} : @{@"percent": @0.4, @"size": @65536, @"used": @233},
        @"cpu": @{@"percent": cpu.lastObject}, @"gpu": @{@"name": @"Apple M4", @"percent": gpu.lastObject},
        @"memory": @{@"percent": mem.lastObject, @"totalGB": @32, @"usedGB": @(used)},
        @"model": off ? @{@"state": @"off"} : @{@"state": loading ? @"loading" : @"ready", @"engineTitle": @"Splash", @"memoryGB": loading ? @12.1 : @22.5, @"title": @"Qwen4 35B turbo (Mac)"},
        @"speed": @{@"tokensPerSecond": off || loading ? @0 : @46.5},
        @"history": @{@"everySeconds": @3, @"cpu": cpu, @"gpu": gpu, @"memory": mem, @"context": @[]}};
    NSSize s = v.frame.size;
    NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:s.width * 2 pixelsHigh:s.height * 2 bitsPerSample:8
        samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
    rep.size = s;
    NSGraphicsContext *g = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep];
    NSGraphicsContext.currentContext = g;
    [[NSColor colorWithSRGBRed:dark ? 0.16 : 0.95 green:dark ? 0.16 : 0.95 blue:dark ? 0.17 : 0.95 alpha:1] setFill];
    NSRectFill(v.bounds);
    [v displayRectIgnoringOpacity:v.bounds inContext:g];
    [g flushGraphics];
    return [[rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:args[2] atomically:YES] ? 0 : 1;
}

@interface Tray : NSObject <NSApplicationDelegate, NSMenuDelegate>
@property NSStatusItem *item;
@property BOOL seenAlive;
@property int misses;
@property NSDate *started;
@property StatsView *figures;
@property NSTimer *refresh;
@property NSURLSession *session;
@property (atomic) NSDictionary *latest;  // the last answer of /api/stats
@property BOOL asking;
@property int silent;                     // questions in a row without an answer
@end

@implementation Tray

- (NSString *)kit {
    NSString *k = NSProcessInfo.processInfo.environment[@"POCKETMIND_KIT"];
    return k.length ? k : [NSBundle.mainBundle.bundlePath stringByDeletingLastPathComponent];
}
- (NSString *)program { return [[self kit] stringByAppendingPathComponent:@"bin/pocketmind-mac"]; }
- (NSString *)home {
    NSString *h = NSProcessInfo.processInfo.environment[@"POCKETMIND_HOME"];
    return h.length ? h : [NSHomeDirectory() stringByAppendingPathComponent:@"pocketmind"];
}

// Runs the program with some words; what it prints goes to the log.
- (void)run:(NSArray<NSString *> *)words wait:(BOOL)wait {
    NSTask *t = [NSTask new];
    t.executableURL = [NSURL fileURLWithPath:[self program]];
    t.arguments = words;
    NSMutableDictionary *env = [NSProcessInfo.processInfo.environment mutableCopy];
    env[@"POCKETMIND_KIT"] = [self kit];
    t.environment = env;
    NSString *logs = [[self home] stringByAppendingPathComponent:@"logs"];
    [NSFileManager.defaultManager createDirectoryAtPath:logs withIntermediateDirectories:YES attributes:nil error:nil];
    NSString *log = [logs stringByAppendingPathComponent:@"app.log"];
    if (![NSFileManager.defaultManager fileExistsAtPath:log]) [NSFileManager.defaultManager createFileAtPath:log contents:nil attributes:nil];
    NSFileHandle *h = [NSFileHandle fileHandleForWritingAtPath:log];
    if (h) { [h seekToEndOfFile]; t.standardOutput = h; t.standardError = h; }
    t.standardInput = NSFileHandle.fileHandleWithNullDevice;
    if (![t launchAndReturnError:nil]) return;
    if (wait) [t waitUntilExit];
}

// The mark (a ball resting in a pocket), drawn for the menu bar.
- (NSImage *)mark {
    NSImage *img = [NSImage imageWithSize:NSMakeSize(18, 18) flipped:YES drawingHandler:^BOOL(NSRect r) {
        NSAffineTransform *t = [NSAffineTransform transform];
        [t translateXBy:1 yBy:1]; [t scaleBy:16.0 / 64.0]; [t concat];
        [NSColor.blackColor setFill]; [pocketPath() fill];
        [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(20, 8, 24, 24)] fill];
        return YES;
    }];
    img.template = YES;  // the menu bar colours it for light and dark
    return img;
}

- (void)applicationDidFinishLaunching:(NSNotification *)n {
    if (![NSFileManager.defaultManager isExecutableFileAtPath:[self program]]) {
        NSAlert *a = [NSAlert new];
        a.messageText = @"Pocketmind cannot start";
        a.informativeText = [NSString stringWithFormat:@"The program was not found at %@. Keep the Pocketmind app in the Pocketmind folder.", [self program]];
        [a runModal]; [NSApp terminate:nil]; return;
    }
    self.started = [NSDate date];
    self.item = [NSStatusBar.systemStatusBar statusItemWithLength:NSSquareStatusItemLength];
    self.item.button.image = [self mark];
    self.item.button.toolTip = @"Pocketmind";
    NSMenu *m = [NSMenu new];
    m.delegate = self;
    self.figures = [[StatsView alloc] initWithFrame:NSMakeRect(0, 0, kWidth, kHeight)];
    self.figures.autoresizingMask = NSViewWidthSizable;
    NSMenuItem *top = [NSMenuItem new];
    top.view = self.figures;
    [m addItem:top];
    [m addItem:NSMenuItem.separatorItem];
    [m addItemWithTitle:@"Open Pocketmind" action:@selector(openPage) keyEquivalent:@""].target = self;
    [m addItem:NSMenuItem.separatorItem];
    [m addItemWithTitle:@"Quit" action:@selector(quitLeave) keyEquivalent:@""].target = self;
    [m addItemWithTitle:@"Quit and stop the model" action:@selector(quitStop) keyEquivalent:@""].target = self;
    self.item.menu = m;
    [self run:@[@"app"] wait:NO];  // starts the program and opens its page (or only opens the page when it already runs)
    [NSTimer scheduledTimerWithTimeInterval:2 target:self selector:@selector(check) userInfo:nil repeats:YES];
}

// Double-clicking the app again shows the page again.
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag { [self openPage]; return NO; }

// The program writes its address to run/ui.url while it runs. Gone = it was quit from the page.
- (void)check {
    if ([self pageAnswers]) { self.seenAlive = YES; self.misses = 0; return; }
    self.misses++;
    if ((self.seenAlive && self.misses >= 2) || (!self.seenAlive && -[self.started timeIntervalSinceNow] > 600)) [NSApp terminate:nil];
}
- (BOOL)pageAnswers {
    NSString *s = [NSString stringWithContentsOfFile:[[self home] stringByAppendingPathComponent:@"run/ui.url"] encoding:NSUTF8StringEncoding error:nil];
    NSRange r = [s rangeOfString:@"/?k="];
    if (!s || r.location == NSNotFound) return NO;
    NSURL *u = [NSURL URLWithString:[[s substringToIndex:r.location] stringByAppendingString:@"/mark.svg"]];
    if (!u) return NO;
    NSMutableURLRequest *req = [NSMutableURLRequest requestWithURL:u];
    req.timeoutInterval = 1.5;
    __block BOOL ok = NO;
    dispatch_semaphore_t sem = dispatch_semaphore_create(0);
    [[NSURLSession.sharedSession dataTaskWithRequest:req completionHandler:^(NSData *d, NSURLResponse *resp, NSError *e) {
        ok = [resp isKindOfClass:NSHTTPURLResponse.class] && ((NSHTTPURLResponse *)resp).statusCode == 200;
        dispatch_semaphore_signal(sem);
    }] resume];
    dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC));
    return ok;
}

// The figures are asked for when the menu opens, and every second while it is open.
- (void)menuWillOpen:(NSMenu *)menu {
    // Wait a moment for the first answer, so the menu does not open with old figures.
    dispatch_semaphore_t sem = dispatch_semaphore_create(0);
    if ([self ask:^{ dispatch_semaphore_signal(sem); }]) dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 150 * NSEC_PER_MSEC));
    self.figures.stats = self.latest;
    self.figures.live = YES;
    [self.refresh invalidate];
    self.refresh = [NSTimer timerWithTimeInterval:1 target:self selector:@selector(askAgain) userInfo:nil repeats:YES];
    for (NSRunLoopMode m in MENU_MODES) [NSRunLoop.mainRunLoop addTimer:self.refresh forMode:m];
}
- (void)menuDidClose:(NSMenu *)menu {
    [self.refresh invalidate]; self.refresh = nil;
    self.figures.live = NO;
}
- (void)askAgain { [self ask:nil]; }

// Asks the program for its figures in the background; one question at a time. NO = nothing was asked.
- (BOOL)ask:(void (^)(void))answered {
    if (self.asking) return NO;
    NSString *s = [NSString stringWithContentsOfFile:[[self home] stringByAppendingPathComponent:@"run/ui.url"] encoding:NSUTF8StringEncoding error:nil];
    s = [s stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSRange r = [s rangeOfString:@"/?k="];
    NSURL *u = s && r.location != NSNotFound ? [NSURL URLWithString:[[s substringToIndex:r.location] stringByAppendingString:@"/api/stats"]] : nil;
    if (!u) { self.latest = nil; self.figures.stats = nil; return NO; }
    if (!self.session) self.session = [NSURLSession sessionWithConfiguration:NSURLSessionConfiguration.ephemeralSessionConfiguration];
    NSMutableURLRequest *req = [NSMutableURLRequest requestWithURL:u cachePolicy:NSURLRequestReloadIgnoringLocalCacheData timeoutInterval:3];
    [req setValue:[s substringFromIndex:NSMaxRange(r)] forHTTPHeaderField:@"X-PM-Token"];
    self.asking = YES;
    [[self.session dataTaskWithRequest:req completionHandler:^(NSData *d, NSURLResponse *resp, NSError *e) {
        BOOL ok = [resp isKindOfClass:NSHTTPURLResponse.class] && ((NSHTTPURLResponse *)resp).statusCode == 200;
        id j = ok && d ? [NSJSONSerialization JSONObjectWithData:d options:0 error:nil] : nil;
        if (![j isKindOfClass:NSDictionary.class]) j = nil;
        if (j) self.latest = j;
        if (answered) answered();
        [NSRunLoop.mainRunLoop performInModes:MENU_MODES block:^{
            self.asking = NO;
            self.silent = j ? 0 : self.silent + 1;
            if (self.silent >= 3) self.latest = nil;  // one slow answer is no reason to empty the panel
            self.figures.stats = self.latest;
        }];
        CFRunLoopWakeUp(CFRunLoopGetMain());
    }] resume];
    return YES;
}

- (void)openPage { [self run:@[@"app"] wait:NO]; }
- (void)quitLeave { [self run:@[@"quit"] wait:YES]; [NSApp terminate:nil]; }
- (void)quitStop { [self run:@[@"quit", @"--stop"] wait:YES]; [NSApp terminate:nil]; }
@end

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        if (argc > 1 && !strcmp(argv[1], "--render")) return renderSample(NSProcessInfo.processInfo.arguments);
        NSApplication *app = NSApplication.sharedApplication;
        Tray *tray = [Tray new];
        app.delegate = tray;
        [app setActivationPolicy:NSApplicationActivationPolicyAccessory];
        [app run];
    }
    return 0;
}
