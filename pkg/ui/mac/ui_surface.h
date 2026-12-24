// How a package that hosts native views (`ui.webview`) hears where `View.surface` slots are.
// Glitched Nova addition, see pkg/UPSTREAM.md.
#ifndef BLOOD_UI_SURFACE_H
#define BLOOD_UI_SURFACE_H

#import <AppKit/AppKit.h>
#include <stdbool.h>
#include <stdint.h>

typedef struct UiSurfacePlace {
    uint32_t slot;
    NSRect   frame;         // In points of the window's metal view, from its top left.
    NSRect   clip;          // The part of `frame` that shows, in the same points.
    float    radii[4];      // Of `frame`: top left, top right, bottom right, bottom left.
    float    clip_radii[4]; // Of `clip`, when a rounded ancestor cuts it.
    float    opacity;
    float    scale;         // Points shown per point of the view's own layout.
    bool     overlay;       // Belongs above the overlay layer, not under it.
} UiSurfacePlace;

// Places every slot the window shows in this frame, in paint order; the window's others hide. Runs
// on the main thread inside the transaction the frame commits in. New views go in `root`, below
// `above` when there is one, except overlay ones, which go on top.
typedef void (*UiSurfacePlacer)(NSView *root, NSView *metal, NSView *above, const UiSurfacePlace *at, uint32_t n);

// Reached by name (`NSClassFromString`), so a program with no window links without `ui`'s host.
@interface UiSurfaceHost : NSObject
+ (void)setPlacer:(UiSurfacePlacer)fn;
@end

// What a hosted view (a direct child of the window's content view) may answer.
@protocol UiHostedSurface <NSObject>
@optional
- (BOOL)uiSurfaceOverlay;      // It stays above the overlay layer, which doesn't cover it.
- (BOOL)uiSurfacePassesWheel;  // The wheel over it scrolls the interface around it.
@end

#endif
