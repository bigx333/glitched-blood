// How many files this program may have open, as in Go: its runtime raises the soft limit to the hard one
// when a program starts, since macOS starts programs with 256, and programs it starts get the first limit
// back, since some still use `select`.
//
// Nothing calls this file. It runs before `main`, and its `posix_spawnp` takes the place of the system's
// for this program's own code, which starts every program but a terminal's with it. A terminal's shell
// comes from `fork` in pkg/pty.
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <signal.h>
#include <spawn.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/wait.h>
#include <unistd.h>
#ifdef __APPLE__
#include <dlfcn.h>
#include <libproc.h>
#include <sys/sysctl.h>
#endif

static struct rlimit first;
static int raised;

static void give_back(void) {
    if (raised) setrlimit(RLIMIT_NOFILE, &first);
}

#ifdef __APPLE__
typedef int spawnp_fn(pid_t *, const char *, const posix_spawn_file_actions_t *, const posix_spawnattr_t *, char *const[], char *const[]);
static spawnp_fn *system_spawnp;
static pthread_mutex_t starting = PTHREAD_MUTEX_INITIALIZER;
#endif

__attribute__((constructor)) static void raise_limit(void) {
#ifdef __APPLE__
    system_spawnp = (spawnp_fn *)dlsym(RTLD_NEXT, "posix_spawnp");
    if (!system_spawnp) return;
#endif
    if (getrlimit(RLIMIT_NOFILE, &first) != 0 || first.rlim_max == 0 || first.rlim_cur >= first.rlim_max - 1) return;
    struct rlimit more = first;
    more.rlim_cur = first.rlim_max - 1;
#ifdef __APPLE__
    int most = 0;
    size_t size = sizeof most;
    if (sysctlbyname("kern.maxfilesperproc", &most, &size, NULL, 0) == 0 && most > 0 && more.rlim_cur > (rlim_t)most) more.rlim_cur = (rlim_t)most;
#endif
    if (more.rlim_cur <= first.rlim_cur || setrlimit(RLIMIT_NOFILE, &more) != 0) return;
    raised = 1;
    pthread_atfork(NULL, NULL, give_back);
}

#ifdef __APPLE__

// The descriptors that are open now, for `free`. NULL when they can't be told.
static struct proc_fdinfo *open_now(int *count) {
    int size = proc_pidinfo(getpid(), PROC_PIDLISTFDS, 0, NULL, 0);
    if (size <= 0) return NULL;
    size += 64 * (int)sizeof(struct proc_fdinfo);
    struct proc_fdinfo *all = malloc((size_t)size);
    if (!all) return NULL;
    size = proc_pidinfo(getpid(), PROC_PIDLISTFDS, 0, all, size);
    if (size <= 0) {
        free(all);
        return NULL;
    }
    *count = size / (int)sizeof(struct proc_fdinfo);
    return all;
}

// `posix_spawn` has no attribute for limits. So this forks, which gives the limit back, and has the system
// turn the child into the program, with all that the caller asked for.
//
// In that mode the system closes what is marked close-on-exec before it does as the caller says, so the
// caller's pipes would be gone. The child takes the marks off, and has everything closed that isn't named
// instead. What the program was to have without being named, usually 0 to 2, is named here.
int posix_spawnp(pid_t *pid, const char *file, const posix_spawn_file_actions_t *actions, const posix_spawnattr_t *attrs, char *const argv[], char *const envp[]) {
    if (!raised) return system_spawnp ? system_spawnp(pid, file, actions, attrs, argv, envp) : ENOSYS;
    posix_spawnattr_t own_attrs = NULL;
    posix_spawn_file_actions_t own_actions = NULL;
    struct proc_fdinfo *fds = NULL;
    int count = 0, say[2] = {-1, -1}, problem = 0;
    pid_t child = -1;
    posix_spawnattr_t *how = (posix_spawnattr_t *)(uintptr_t)attrs;
    posix_spawn_file_actions_t *what = (posix_spawn_file_actions_t *)(uintptr_t)actions;
    if (!how) {
        if ((problem = posix_spawnattr_init(&own_attrs)) != 0) return problem;
        how = &own_attrs;
    }
    if (!what) {
        if ((problem = posix_spawn_file_actions_init(&own_actions)) != 0) goto done;
        what = &own_actions;
    }
    // One start at a time, or another child could get a copy of `say` before it's marked.
    pthread_mutex_lock(&starting);
    if (!(fds = open_now(&count))) problem = ENOMEM;
    // Tells why the program didn't start; it closes by itself when it does.
    if (problem == 0 && (pipe(say) != 0 || fcntl(say[0], F_SETFD, FD_CLOEXEC) != 0 || fcntl(say[1], F_SETFD, FD_CLOEXEC) != 0)) problem = errno;
    if (problem == 0 && (child = fork()) < 0) problem = errno;
    if (child == 0) {
        // Only what is safe between fork and exec; the system keeps `malloc` usable here. The caller's
        // actions may only be changed on this side: they can be a copy, whose memory the caller frees.
        short flags = 0;
        int e = posix_spawnattr_getflags(how, &flags);
        for (int i = 0; i < count && e == 0; i++) {
            int marks = fcntl(fds[i].proc_fd, F_GETFD);
            if (marks < 0) continue;
            if (marks & FD_CLOEXEC) fcntl(fds[i].proc_fd, F_SETFD, marks & ~FD_CLOEXEC);
            else e = posix_spawn_file_actions_addinherit_np(what, fds[i].proc_fd);
        }
        if (e == 0) e = posix_spawnattr_setflags(how, (short)(flags | POSIX_SPAWN_SETEXEC | POSIX_SPAWN_CLOEXEC_DEFAULT));
        if (e == 0) e = system_spawnp(NULL, file, what, how, argv, envp);
        while (write(say[1], &e, sizeof e) < 0 && errno == EINTR) {}
        _exit(127);
    }
    if (say[1] >= 0) close(say[1]);
    pthread_mutex_unlock(&starting);
    if (problem == 0) {
        int e = 0;
        ssize_t n;
        do n = read(say[0], &e, sizeof e); while (n < 0 && errno == EINTR);
        if (n == (ssize_t)sizeof e) {
            problem = e;
            while (waitpid(child, NULL, 0) < 0 && errno == EINTR) {}
        } else if (pid) *pid = child;
    }
    if (say[0] >= 0) close(say[0]);
    free(fds);
done:
    if (own_actions) posix_spawn_file_actions_destroy(&own_actions);
    if (own_attrs) posix_spawnattr_destroy(&own_attrs);
    return problem;
}

#elif defined(__linux__)

static int start_at(pid_t *pid, const char *path, const posix_spawn_file_actions_t *actions, const posix_spawnattr_t *attrs, char *const argv[], char *const envp[]) {
    pid_t child = 0;
    int e = posix_spawn(&child, path, actions, attrs, argv, envp);
    if (e != 0) return e;
    // It may have run for a moment with the higher limit.
    if (raised) prlimit(child, RLIMIT_NOFILE, &first, NULL);
    if (pid) *pid = child;
    return 0;
}

int posix_spawnp(pid_t *pid, const char *file, const posix_spawn_file_actions_t *actions, const posix_spawnattr_t *attrs, char *const argv[], char *const envp[]) {
    if (!*file) return ENOENT;
    if (strchr(file, '/')) return start_at(pid, file, actions, attrs, argv, envp);
    const char *dirs = getenv("PATH");
    if (!dirs) dirs = "/usr/local/bin:/bin:/usr/bin";
    size_t length = strlen(file);
    int denied = 0;
    for (const char *at = dirs;; at++) {
        const char *end = strchrnul(at, ':');
        size_t n = (size_t)(end - at);
        char path[4096];
        if (n + length + 2 <= sizeof path) {
            memcpy(path, at, n);
            if (n) path[n++] = '/';
            memcpy(path + n, file, length + 1);
            int e = start_at(pid, path, actions, attrs, argv, envp);
            if (e == EACCES) denied = 1;
            else if (e != ENOENT && e != ENOTDIR) return e;
        }
        if (!*end) return denied ? EACCES : ENOENT;
        at = end;
    }
}

#endif
