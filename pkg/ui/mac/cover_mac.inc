// Windows nobody can see (Glitched Nova addition, see pkg/UPSTREAM.md). Included by shell_mac.m after
// set_display_link_active's fields are known.
//
// Behind other windows, minimised or on another space, a window gets its drawables back late or never.
// It keeps running, with ticks at a tenth of a second in place of the display's, and its frames are
// drawn when a drawable is at hand (a shared or photographed window stays alive) and skipped when not
// (drawable_mac.inc). Seen again, it draws itself anew.
#define COVERED_TICK_S 0.1

static void cover_stop(MacShell *s) {
    [s->cover_timer invalidate];
    s->cover_timer = nil;
}

// Whether ticks for `s` come from the slow timer now, which `active` starts and stops.
static bool cover_ticks(MacShell *s, bool active) {
    if (!s->covered || !active) {
        cover_stop(s);
        return false;
    }
    if (s->cover_timer) return true;
    uint64_t handle = s->handle;
    s->cover_timer = [NSTimer timerWithTimeInterval:COVERED_TICK_S repeats:YES block:^(NSTimer *timer) {
        BORROW_SHELL(t, handle);
        if (!t || t->cover_timer != timer) {
            [timer invalidate];
            return;
        }
        inbox_push(t, (HostEvent){ .kind = 1u, .t_ns = shell_now_ns(t) });
        post_wakeup_event();
    }];
    [NSRunLoop.mainRunLoop addTimer:s->cover_timer forMode:NSRunLoopCommonModes];
    return true;
}

static void set_display_link_active(MacShell *s, bool active);

static void cover_changed(MacShell *s, bool covered) {
    if (s->headless || covered == s->covered) return;
    s->covered = covered;
    ui_metal_set_covered(s->metal, covered);
    if (covered) ui_metal_drop_held(s->metal); // Nobody sees the transition it's for.
    set_display_link_active(s, s->wants_ticks);
    if (!covered) on_icon_ready(s); // Repaints, whatever became of the last frames.
}
