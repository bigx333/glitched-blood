// differ A.png B.png X Y W H [X Y W H ...]: for each place, in points of a screen 1440 wide, how many of its pixels look
// different in the two pictures, in per cent. "Different" is more than 16 of 255 in a channel, or $BY.
#import <AppKit/AppKit.h>

static NSBitmapImageRep *open_png(const char *path) {
    NSData *d = [NSData dataWithContentsOfFile:@(path)];
    return d ? [NSBitmapImageRep imageRepWithData:d] : nil;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc < 7 || (argc - 3) % 4) { fprintf(stderr, "differ A.png B.png X Y W H ...\n"); return 2; }
        NSBitmapImageRep *a = open_png(argv[1]), *b = open_png(argv[2]);
        if (!a || !b || a.pixelsWide != b.pixelsWide || a.pixelsHigh != b.pixelsHigh || a.bitsPerPixel != b.bitsPerPixel || a.bitsPerSample != 8) { fprintf(stderr, "differ: two pictures of one size and kind\n"); return 1; }
        const int by = getenv("BY") ? atoi(getenv("BY")) : 16;
        const NSInteger step = a.bitsPerPixel / 8, scale = MAX(a.pixelsWide / 1440, 1);
        for (int i = 3; i < argc; i += 4) {
            const NSInteger x0 = MAX(atoi(argv[i]) * scale, 0), y0 = MAX(atoi(argv[i + 1]) * scale, 0);
            const NSInteger x1 = MIN(x0 + atoi(argv[i + 2]) * scale, a.pixelsWide), y1 = MIN(y0 + atoi(argv[i + 3]) * scale, a.pixelsHigh);
            long all = 0, other = 0;
            for (NSInteger y = y0; y < y1; y++) for (NSInteger x = x0; x < x1; x++, all++) {
                const uint8_t *p = a.bitmapData + y * a.bytesPerRow + x * step, *q = b.bitmapData + y * b.bytesPerRow + x * step;
                for (int c = 0; c < 3; c++) if (abs(p[c] - q[c]) > by) { other++; break; }
            }
            printf("%.3f\n", all ? 100.0 * (double)other / (double)all : 0.0);
        }
    }
    return 0;
}
