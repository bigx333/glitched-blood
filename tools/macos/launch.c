// The main program of a development build of the app. It gives the build its own name and data folder, so
// that it never meets an installed Nova, and then becomes the real program beside it, `nova`. A build
// with the original's identity has no such step.
//
// NOVA_NAME and NOVA_DATA (a folder in the home directory) are set by tools/build-macos.sh.
#include <limits.h>
#include <mach-o/dyld.h>
#include <pwd.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <unistd.h>

enum { REFUSED = 64 };

static int is_blank(const char *s) { return s == NULL || s[strspn(s, " \t")] == '\0'; }

// Resolves the links in the part of `path` that exists.
static void resolve(const char *path, char out[PATH_MAX]) {
    char head[PATH_MAX], tail[PATH_MAX] = "", found[PATH_MAX];
    if (path[0] != '/') {
        if (getcwd(found, sizeof found) == NULL) found[0] = '\0';
        snprintf(head, sizeof head, "%s/%s", found, path);
    } else {
        snprintf(head, sizeof head, "%s", path);
    }
    while (realpath(head, found) == NULL) {
        char *slash = strrchr(head, '/');
        if (slash == NULL || slash == head) { snprintf(found, sizeof found, "/"); break; }
        char rest[PATH_MAX];
        snprintf(rest, sizeof rest, "%s%s", slash, tail);
        snprintf(tail, sizeof tail, "%s", rest);
        *slash = '\0';
    }
    char whole[PATH_MAX];
    snprintf(whole, sizeof whole, "%s%s", strcmp(found, "/") == 0 ? "" : found, tail);
    snprintf(out, PATH_MAX, "%s", whole);
}

// Whether `path` is the installed Nova's data, `~/.glitched-nova` or `~/.glitched-nova-dev`, or inside.
static int is_installed_data(const char *path) {
    char full[PATH_MAX], wide[PATH_MAX], home[PATH_MAX], theirs[PATH_MAX];
    const struct passwd *me = getpwuid(getuid());
    if (me == NULL) return 0;
    if (path[0] == '~' && (path[1] == '/' || path[1] == '\0')) {
        const char *h = getenv("HOME");
        snprintf(wide, sizeof wide, "%s%s", h != NULL ? h : me->pw_dir, path + 1);
        path = wide;
    }
    resolve(path, full);
    resolve(me->pw_dir, home);
    snprintf(theirs, sizeof theirs, "%s/.glitched-nova", home);
    // The disk usually doesn't tell capitals from small letters.
    return strncasecmp(full, theirs, strlen(theirs)) == 0;
}

static int refuse(const char *path) {
    fprintf(stderr, NOVA_NAME ": refused: %s is the data of the installed Nova. This is a development build; give it another --data-dir.\n", path);
    return REFUSED;
}

int main(int argc, char **argv) {
    char self[PATH_MAX], real[PATH_MAX], program[PATH_MAX], data[PATH_MAX];
    uint32_t size = sizeof self;
    if (_NSGetExecutablePath(self, &size) != 0 || realpath(self, real) == NULL) return 1;
    char *slash = strrchr(real, '/');
    *slash = '\0';
    snprintf(program, sizeof program, "%s/nova", real);

    if (is_blank(getenv("NOVA_APP_NAME"))) setenv("NOVA_APP_NAME", NOVA_NAME, 1);
    if (is_blank(getenv("NOVA_DATA_DIR"))) {
        const char *home = getenv("HOME");
        if (is_blank(home)) { fprintf(stderr, NOVA_NAME ": HOME isn't set\n"); return 1; }
        snprintf(data, sizeof data, "%s/" NOVA_DATA, home);
        setenv("NOVA_DATA_DIR", data, 1);
    }
    if (is_installed_data(getenv("NOVA_DATA_DIR"))) return refuse(getenv("NOVA_DATA_DIR"));
    for (int i = 1; i < argc; i++) {
        const char *arg = argv[i], *dir = NULL;
        if (arg[0] == '-' && arg[1] == '-') arg++;
        if (strcmp(arg, "-data-dir") == 0) dir = argv[i + 1];
        else if (strncmp(arg, "-data-dir=", 10) == 0) dir = arg + 10;
        if (dir != NULL && is_installed_data(dir)) return refuse(dir);
    }
    argv[0] = program;
    execv(program, argv);
    perror(program);
    return 1;
}
