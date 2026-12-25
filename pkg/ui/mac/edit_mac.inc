// The Edit menu for fields the engine draws (Glitched Nova addition, see pkg/UPSTREAM.md). Their keys never
// go through the menu (menu_bar_perform_key), so a click on its items comes back as the keys they stand for.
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
- (void)undo:(id)sender { (void)sender; edit_push(self.shellHandle, 'z', 1u); }
- (void)redo:(id)sender { (void)sender; edit_push(self.shellHandle, 'z', 1u | 2u); }
- (void)cut:(id)sender { (void)sender; edit_push(self.shellHandle, 'x', 1u); }
- (void)copy:(id)sender { (void)sender; edit_push(self.shellHandle, 'c', 1u); }
- (void)paste:(id)sender { (void)sender; edit_push(self.shellHandle, 'v', 1u); }
- (void)pasteAsPlainText:(id)sender { [self paste:sender]; } // They take only plain text.
- (void)delete:(id)sender { (void)sender; edit_push(self.shellHandle, 127, 0u); }
- (void)selectAll:(id)sender { (void)sender; edit_push(self.shellHandle, 'a', 1u); }
@end

// The keys of Paste and Match Style are those of Paste for such a field, in an app whose menu has the item.
static uint32_t edit_mods(NSEvent *e, uint32_t mods) {
    if (mods != (1u | 2u | 4u) || e.keyCode != kVK_ANSI_V) return mods;
    return g_edit_menu && [g_edit_menu indexOfItemWithTarget:nil andAction:@selector(pasteAsPlainText:)] >= 0 ? 1u : mods;
}
