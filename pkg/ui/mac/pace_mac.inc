// How often the display link ticks (Glitched Nova addition, see pkg/UPSTREAM.md). Included by shell_mac.m before
// set_display_link_active.
//
// What spins or shimmers for as long as something works looks as good at 60 pictures a second. The link is asked for
// that, rather than ticks being skipped: a skipped one still wakes the app, and a ProMotion display then slows down too.
#define STEADY_HZ 60.0

// The ticks a second to ask for on a display of `hz`, evenly spaced: a whole number of refreshes apart, and no more
// than STEADY_HZ of them. 0 is the display's own rate, for one that isn't faster or doesn't tell.
static float steady_rate(double hz) {
    if (!isfinite(hz) || hz <= 0.0) return 0.0f;
    // A display of 120 may call itself 119.88, and one of 60 a little more than that.
    double every = ceil(hz / STEADY_HZ - 0.05);
    return every <= 1.0 ? 0.0f : (float)(hz / every);
}

// 120 Hz on a ProMotion display: 80 as the floor keeps a slow frame from settling the whole window into 60, and 120
// as the ceiling and the preferred rate.
static void set_link_rate(MacShell *s, float rate) API_AVAILABLE(macos(14.0)) {
    CADisplayLink *dl = (CADisplayLink *)s->display_link;
    s->link_rate = rate;
    if (![dl respondsToSelector:@selector(setPreferredFrameRateRange:)]) return;
    dl.preferredFrameRateRange = rate > 0.0f ? CAFrameRateRangeMake(rate, rate, rate) : CAFrameRateRangeMake(80.0f, 120.0f, 120.0f);
}

// Asks for the rate the last frame wants, on the display the window is on now.
static void pace_link(MacShell *s) API_AVAILABLE(macos(14.0)) {
    float rate = s->steady ? steady_rate((double)s->window.screen.maximumFramesPerSecond) : 0.0f;
    if (rate != s->link_rate) set_link_rate(s, rate);
}
