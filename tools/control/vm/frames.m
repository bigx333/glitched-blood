// What the display shows while a program opens, frame by frame (from the chat agent's comparison with the original).
//   frames take DIR SECONDS PROGRAM ARGS...  starts it with our environment and keeps every frame that differs from the one
//                                            before, as DIR/MILLISECONDS.gray. Says when its window was there, and whose it is.
//   frames find DIR X Y W H                  looks for what is in that place of the last frame in each of the others: a line
//                                            for each with its time, how far down it lies there, and how much of it (0 to 1)
//   frames png FILE.gray OUT.png             a picture of a frame
#import <AppKit/AppKit.h>
#import <IOSurface/IOSurface.h>
#include <dlfcn.h>
#include <libproc.h>
#include <mach/mach_time.h>
#include <spawn.h>
extern char **environ;
typedef void (^Got)(int32_t status, uint64_t shown, IOSurfaceRef s, void *update);
typedef void *(*Make)(CGDirectDisplayID, size_t, size_t, int32_t, CFDictionaryRef, dispatch_queue_t, Got);
typedef CGError (*Go)(void *);
static int DW, DH;
static double ms(uint64_t t) { static mach_timebase_info_data_t b; if (!b.denom) mach_timebase_info(&b); return (double)t * b.numer / b.denom / 1e6; }

// The process of a large window of a program called like ours, which its starter may have handed over to.
static pid_t window_of(NSString *folder) {
    NSArray *all = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID));
    for (NSDictionary *w in all) {
        CGRect r; CGRectMakeWithDictionaryRepresentation((CFDictionaryRef)w[(id)kCGWindowBounds], &r);
        char path[PROC_PIDPATHINFO_MAXSIZE] = {0}; pid_t pid = [w[(id)kCGWindowOwnerPID] intValue]; proc_pidpath(pid, path, sizeof path);
        if (r.size.width > 600 && r.size.height > 400 && [@(path) hasPrefix:folder]) return pid;
    }
    return 0;
}

static int take(int argc, char **argv) {
    NSString *dir = @(argv[2]), *folder = [@(argv[4]) stringByDeletingLastPathComponent]; double secs = atof(argv[3]);
    Make make = (Make)dlsym(RTLD_DEFAULT, "CGDisplayStreamCreateWithDispatchQueue"); Go start = (Go)dlsym(RTLD_DEFAULT, "CGDisplayStreamStart");
    NSMutableArray<NSData *> *seen = [NSMutableArray array]; NSMutableArray<NSNumber *> *at = [NSMutableArray array];
    void *stream = make(CGMainDisplayID(), DW, DH, 'BGRA', NULL, dispatch_queue_create("frames", DISPATCH_QUEUE_SERIAL), ^(int32_t status, uint64_t shown, IOSurfaceRef s, void *u) {
        (void)u; if (status || !s) return;
        IOSurfaceLock(s, kIOSurfaceLockReadOnly, NULL);
        const uint8_t *b = IOSurfaceGetBaseAddress(s); size_t row = IOSurfaceGetBytesPerRow(s);
        NSMutableData *g = [NSMutableData dataWithLength:(NSUInteger)DW * DH]; uint8_t *o = g.mutableBytes;
        for (int y = 0; y < DH; y++) for (int x = 0; x < DW; x++) { const uint8_t *p = b + y * row + x * 4; o[y * DW + x] = (uint8_t)((p[0] * 29 + p[1] * 150 + p[2] * 77) >> 8); }
        IOSurfaceUnlock(s, kIOSurfaceLockReadOnly, NULL);
        @synchronized (seen) { [seen addObject:g]; [at addObject:@(ms(shown))]; }
    });
    if (!stream || start(stream)) { fprintf(stderr, "frames: no display stream\n"); return 1; }
    usleep(600000);
    NSUInteger from; @synchronized (seen) { from = seen.count; }
    posix_spawnattr_t a; posix_spawnattr_init(&a); posix_spawnattr_setflags(&a, POSIX_SPAWN_SETSID);
    posix_spawn_file_actions_t fa; posix_spawn_file_actions_init(&fa);
    posix_spawn_file_actions_addopen(&fa, 0, "/dev/null", O_RDONLY, 0); posix_spawn_file_actions_addopen(&fa, 1, "app.log", O_WRONLY | O_CREAT | O_APPEND, 0644); posix_spawn_file_actions_adddup2(&fa, 1, 2);
    pid_t child = 0, pid = 0; double t0 = ms(mach_absolute_time()), listed = -1; int e = posix_spawn(&child, argv[4], &fa, &a, argv + 4, environ);
    if (e) { fprintf(stderr, "frames: %s: %s\n", argv[4], strerror(e)); return 1; }
    while (ms(mach_absolute_time()) - t0 < secs * 1000) @autoreleasepool { if (!pid && (pid = window_of(folder))) listed = ms(mach_absolute_time()) - t0; usleep(pid ? 50000 : 4000); }
    NSArray<NSData *> *f; NSArray<NSNumber *> *w; @synchronized (seen) { f = [seen copy]; w = [at copy]; }
    NSUInteger kept = 0; const void *was = NULL;
    for (NSUInteger i = from; i < f.count; i++) {
        if (was && !memcmp(was, f[i].bytes, f[i].length)) continue;
        was = f[i].bytes; kept++; [f[i] writeToFile:[NSString stringWithFormat:@"%@/%05.0f.gray", dir, w[i].doubleValue - t0] atomically:NO];
    }
    printf("{\"pid\": %d, \"listed\": %.0f, \"frames\": %lu}\n", pid, listed, (unsigned long)kept);
    return 0;
}

static int find(char **argv) {
    NSString *dir = @(argv[2]); int X = atoi(argv[3]), Y = atoi(argv[4]), W = atoi(argv[5]), H = atoi(argv[6]);
    NSArray<NSString *> *all = [[[NSFileManager.defaultManager contentsOfDirectoryAtPath:dir error:nil] filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"SELF ENDSWITH '.gray'"]] sortedArrayUsingSelector:@selector(compare:)];
    X = MAX(X, 0); Y = MAX(Y, 0); W = MIN(W, DW - X); H = MIN(H, DH - Y);
    if (!all.count || W <= 0 || H <= 0) { fprintf(stderr, "frames: nothing to look at\n"); return 1; }
    NSData *last = [NSData dataWithContentsOfFile:[dir stringByAppendingPathComponent:all.lastObject]]; const uint8_t *t = last.bytes;
    long tones[256] = {0}; for (int y = Y; y < Y + H; y++) for (int x = X; x < X + W; x++) tones[t[y * DW + x]]++;
    int paper = 0; for (int i = 1; i < 256; i++) if (tones[i] > tones[paper]) paper = i;
    // The letters, wherever they differ clearly from what they stand on.
    int *px = malloc(sizeof(int) * W * H), *py = malloc(sizeof(int) * W * H); long n = 0;
    for (int y = Y; y < Y + H; y++) for (int x = X; x < X + W; x++) if (abs((int)t[y * DW + x] - paper) > 40) { px[n] = x; py[n++] = y; }
    if (n < 50) { fprintf(stderr, "frames: there is nothing written there\n"); return 1; }
    for (NSString *name in all) @autoreleasepool {
        NSData *g = [NSData dataWithContentsOfFile:[dir stringByAppendingPathComponent:name]]; const uint8_t *f = g.bytes; double best = 0; int down = 0;
        for (int k = 0; k <= 600; k++) { // 0, 1, -1, 2, -2 ...: the nearest place wins
            int d = k % 2 ? (k + 1) / 2 : -k / 2; long same = 0;
            for (long i = 0; i < n; i++) { int y = py[i] + d; same += y >= 0 && y < DH && abs((int)f[y * DW + px[i]] - (int)t[py[i] * DW + px[i]]) <= 30; }
            if ((double)same / n > best + 0.005) { best = (double)same / n; down = d; }
        }
        printf("%d %d %.2f\n", name.intValue, down, best);
    }
    return 0;
}

int main(int argc, char **argv) { @autoreleasepool {
    CGRect b = CGDisplayBounds(CGMainDisplayID()); DW = (int)b.size.width; DH = (int)b.size.height;
    if (argc >= 5 && !strcmp(argv[1], "take")) return take(argc, argv);
    if (argc == 7 && !strcmp(argv[1], "find")) return find(argv);
    if (argc == 4 && !strcmp(argv[1], "png")) {
        NSBitmapImageRep *p = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:DW pixelsHigh:DH bitsPerSample:8 samplesPerPixel:1 hasAlpha:NO isPlanar:NO colorSpaceName:NSDeviceWhiteColorSpace bytesPerRow:DW bitsPerPixel:8];
        memcpy(p.bitmapData, [NSData dataWithContentsOfFile:@(argv[2])].bytes, (size_t)DW * DH); return ![[p representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:@(argv[3]) atomically:YES];
    }
    fprintf(stderr, "frames: take, find or png\n"); return 2;
} }
