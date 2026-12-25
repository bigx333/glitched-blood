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
    bool     overlay;       // Drawn in an overlay, which is cut open where it shows.
    bool     blocked;       // Something over all of it keeps its keys.
    const NSRect *over;     // What lies over it and takes the pointer there, in the same points.
    uint32_t over_n;
} UiSurfacePlace;

// Places every slot the window shows in this frame, in paint order; the window's others hide. Runs
// on the main thread inside the transaction the frame commits in. All views go in `root`, below `above`, the
// overlay layer, when there is one, and overlay ones over the others.
typedef void (*UiSurfacePlacer)(NSView *root, NSView *metal, NSView *above, const UiSurfacePlace *at, uint32_t n);

// Reached by name (`NSClassFromString`), so a program with no window links without `ui`'s host.
@interface UiSurfaceHost : NSObject
+ (void)setPlacer:(UiSurfacePlacer)fn;
@end

@interface UiSurfaceHost (Keys)
// A key that `view` had the keyboard for and has no use for; nil for an Escape that came as a command. NO when it
// has to go on up the responder chain.
+ (BOOL)keyLeft:(NSEvent *)e in:(NSView *)view;
@end

// What a hosted view (a direct child of the window's content view) may answer.
@protocol UiHostedSurface <NSObject>
@optional
- (BOOL)uiSurfaceOverlay;      // It is drawn in an overlay: where its `hitTest:` takes the pointer, the overlay layer doesn't.
- (BOOL)uiSurfaceBlocked;      // An overlay over it keeps its keys.
- (BOOL)uiSurfacePassesWheel;  // The wheel over it scrolls the interface around it.
@end

#endif
