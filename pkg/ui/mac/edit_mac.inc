// The items of the Edit menu that upstream leaves out, for fields the engine draws (Glitched Nova addition, see
// pkg/UPSTREAM.md): a click on one comes back as the keys it stands for, as shell_mac.m does for the others.
// Included by shell_mac.m before the poll loop.

static void edit_push(uint64_t handle, int32_t key, uint32_t mods) {
    BORROW_SHELL(s, handle);
    if (!s) return;
    const uint64_t ts = shell_now_ns(s);
    inbox_push(s, (HostEvent){ .kind = 7u, .mods = mods, .a = key, .t_ns = ts });
    inbox_push(s, (HostEvent){ .kind = UI_EV_KEY_UP, .mods = mods, .a = key, .t_ns = ts });
    post_wakeup_event();
}

@interface UiMetalView (Edit)
@end

@implementation UiMetalView (Edit)
- (void)pasteAsPlainText:(id)sender { [self paste:sender]; } // They take only plain text.
- (void)delete:(id)sender { (void)sender; edit_push(self.shellHandle, 127, 0u); }
@end

// Runs the item of `menu` with these keys, but none of Services: AppKit offers a key to the view before the menu
// bar, and we the other way round, so another program's service, such as Stickies' on Shift Command Y, would
// take a shortcut of the app's. A service needs a selection it's told of, and the engine's fields tell of none.
static bool menu_perform_key(NSMenu *menu, NSEvent *e) {
    NSMenu *services = NSApp.servicesMenu;
    NSInteger at = services && services.supermenu == menu ? [menu indexOfItemWithSubmenu:services] : -1;
    if (at < 0) return [menu performKeyEquivalent:e];
    NSMenuItem *holder = [menu itemAtIndex:at];
    holder.submenu = nil;
    bool done = [menu performKeyEquivalent:e];
    holder.submenu = services;
    return done;
}

// The keys of Paste and Match Style are those of Paste for such a field, in an app whose menu has the item.
static uint32_t edit_mods(NSEvent *e, uint32_t mods) {
    if (mods != (1u | 2u | 4u) || e.keyCode != kVK_ANSI_V) return mods;
    return g_edit_menu && [g_edit_menu indexOfItemWithTarget:nil andAction:@selector(pasteAsPlainText:)] >= 0 ? 1u : mods;
}
