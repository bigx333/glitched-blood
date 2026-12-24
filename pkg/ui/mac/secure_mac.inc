// Typing into a secret field (Glitched Nova addition, see pkg/UPSTREAM.md). Included by shell_mac.m
// before its views and delegates.
//
// Secure keyboard entry keeps other processes from reading keys, and it is the whole machine's: while
// one process has it on, no other can see what is typed, even into itself. So it is on only while the
// key window's caret is in a secret field (`UiImeCursor.pad`), and every change of that comes through
// secure_sync, which calls the system once each way.

static bool g_secure_on;

#ifdef UI_NOVA_TEST
// Lets the native checks count the calls, and say which hidden window is key.
int (*ui_test_secure_call)(bool on);
uint64_t ui_test_key_host;
#endif

static bool secure_window_is_key(const MacShell *s) {
#ifdef UI_NOVA_TEST
    if (ui_test_secure_call) return ui_test_key_host == s->handle;
#endif
    return s->window.isKeyWindow;
}

static void secure_set(bool on) {
    if (on == g_secure_on) return;
    g_secure_on = on;
#ifdef UI_NOVA_TEST
    if (ui_test_secure_call) { ui_test_secure_call(on); return; }
#endif
    if (on) (void)EnableSecureEventInput();
    else (void)DisableSecureEventInput();
}

static void secure_off_at_exit(void) { secure_set(false); }

static bool visit_secure_shell(void *shell, void *want) {
    MacShell *s = shell;
    if (!s || s->headless || !s->window || !secure_window_is_key(s)) return false;
    pthread_mutex_lock(&s->mu);
    bool secret = s->ime_cursor.active != 0u && s->ime_cursor.pad != 0u;
    pthread_mutex_unlock(&s->mu);
    if (secret) *(bool *)want = true;
    return secret;
}

// Call after anything that moves the caret, the key window, or closes one. Main thread; others hop.
static void secure_sync(void) {
    if (![NSThread isMainThread]) {
        dispatch_async(dispatch_get_main_queue(), ^{ secure_sync(); });
        return;
    }
    bool want = false;
    (void)ui_host_table_for_each(&g_shells, visit_secure_shell, &want);
    if (want && !g_secure_on) {
        static bool registered;
        if (!registered) registered = atexit(secure_off_at_exit) == 0;
    }
    secure_set(want);
}

static bool shell_is_secret(MacShell *s) {
    pthread_mutex_lock(&s->mu);
    bool secret = s->ime_cursor.active != 0u && s->ime_cursor.pad != 0u;
    pthread_mutex_unlock(&s->mu);
    return secret;
}

// As in AppKit's secure fields, only keyboards of Latin letters type into it, which compose nothing.
static void secure_input_sources(MacShell *s, bool secret) {
    if (s->headless || !s->metal_view) return;
    s->metal_view.inputContext.allowedInputSourceLocales = secret ? @[NSAllRomanInputSourcesLocaleIdentifier] : nil;
}
