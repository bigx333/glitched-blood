// Whether something that an agent started still runs: a dev server, a watch, a command in the background.
#define _GNU_SOURCE
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include <unistd.h>

typedef struct {
    int32_t pid, parent, group;
    int64_t started_ms; // since 1970
} one;

#ifdef __APPLE__
#include <libproc.h>
#include <sys/sysctl.h>

// This user's processes. NULL when they can't be listed.
static one *all_processes(int *count) {
    int bytes = proc_listpids(PROC_UID_ONLY, (uint32_t)getuid(), NULL, 0);
    if (bytes <= 0) return NULL;
    bytes += 64 * (int)sizeof(pid_t);
    pid_t *pids = malloc((size_t)bytes);
    if (!pids) return NULL;
    bytes = proc_listpids(PROC_UID_ONLY, (uint32_t)getuid(), pids, bytes);
    int n = bytes > 0 ? bytes / (int)sizeof(pid_t) : 0;
    one *out = n > 0 ? calloc((size_t)n, sizeof *out) : NULL;
    *count = 0;
    for (int i = 0; out && i < n; i++) {
        struct proc_bsdinfo b;
        // One that has just ended is left out.
        if (proc_pidinfo(pids[i], PROC_PIDTBSDINFO, 0, &b, (int)sizeof b) != (int)sizeof b || b.pbi_status == SZOMB) continue;
        out[(*count)++] = (one){(int32_t)b.pbi_pid, (int32_t)b.pbi_ppid, (int32_t)b.pbi_pgid, (int64_t)b.pbi_start_tvsec * 1000 + (int64_t)b.pbi_start_tvusec / 1000};
    }
    free(pids);
    return out;
}

// The arguments and the environment. The system keeps those of its own programs to itself.
static char *surroundings(int32_t pid, size_t *size) {
    int limit = 0;
    size_t n = sizeof limit;
    if (sysctl((int[]){CTL_KERN, KERN_ARGMAX}, 2, &limit, &n, NULL, 0) != 0 || limit <= 0) return NULL;
    char *text = malloc((size_t)limit);
    *size = (size_t)limit;
    if (text && sysctl((int[]){CTL_KERN, KERN_PROCARGS2, pid}, 3, text, size, NULL, 0) == 0) return text;
    free(text);
    return NULL;
}
#else
#include <dirent.h>
#include <stdio.h>
#include <sys/stat.h>
#include <time.h>

static int64_t clock_ms(clockid_t id) {
    struct timespec t;
    clock_gettime(id, &t);
    return (int64_t)t.tv_sec * 1000 + t.tv_nsec / 1000000;
}

static one *all_processes(int *count) {
    DIR *dir = opendir("/proc");
    if (!dir) return NULL;
    int room = 256;
    one *out = calloc((size_t)room, sizeof *out);
    int64_t boot = clock_ms(CLOCK_REALTIME) - clock_ms(CLOCK_BOOTTIME);
    int64_t ticks = sysconf(_SC_CLK_TCK);
    *count = 0;
    for (struct dirent *e; out && (e = readdir(dir));) {
        int pid = atoi(e->d_name);
        char path[64], line[1024];
        struct stat st;
        if (pid <= 0) continue;
        snprintf(path, sizeof path, "/proc/%d/stat", pid);
        FILE *f = fopen(path, "r");
        if (!f) continue;
        size_t n = fread(line, 1, sizeof line - 1, f);
        int mine = fstat(fileno(f), &st) == 0 && st.st_uid == getuid();
        fclose(f);
        line[n] = 0;
        // The name in brackets may have anything in it.
        char *rest = strrchr(line, ')'), state;
        int parent, group;
        unsigned long long started;
        if (!mine || !rest || sscanf(rest + 1, " %c %d %d %*d %*d %*d %*u %*u %*u %*u %*u %*u %*u %*d %*d %*d %*d %*d %*d %llu", &state, &parent, &group, &started) != 4 || state == 'Z') continue;
        if (*count == room) {
            one *more = realloc(out, 2 * (size_t)room * sizeof *out);
            if (!more) break;
            out = more;
            room *= 2;
        }
        out[(*count)++] = (one){pid, parent, group, boot + (int64_t)started * 1000 / ticks};
    }
    closedir(dir);
    return out;
}

static char *surroundings(int32_t pid, size_t *size) {
    char path[64];
    snprintf(path, sizeof path, "/proc/%d/environ", pid);
    FILE *f = fopen(path, "r");
    if (!f) return NULL;
    size_t room = 1 << 20;
    char *text = malloc(room);
    *size = text ? fread(text, 1, room, f) : 0;
    fclose(f);
    return text;
}
#endif

static int is_below(const one *all, int n, int32_t parent, int32_t top) {
    for (int depth = 0; parent > 1 && depth < 64; depth++) {
        if (parent == top) return 1;
        int i = 0;
        while (i < n && all[i].pid != parent) i++;
        if (i == n) return 0;
        parent = all[i].parent;
    }
    return 0;
}

// 1 if something runs that began at `since_ms` or later and belongs to the agent `pid`: it's below that
// process, in its group, or has `mark` in its environment, which also finds what let go of its parent. 0 if
// nothing does, -1 if it can't be told.
int32_t nova_agent_left_running(int32_t pid, int64_t since_ms, const uint8_t *mark, size_t mark_size) {
    int n = 0, found = 0, saw_agent = 0;
    one *all = all_processes(&n);
    if (!all) return -1;
    for (int i = 0; i < n && !found; i++) {
        if (all[i].pid == pid) saw_agent = 1;
        if (all[i].pid == pid || all[i].started_ms < since_ms) continue;
        if (all[i].group == pid || is_below(all, n, all[i].parent, pid)) {
            found = 1;
        } else if (mark_size > 0 && all[i].pid != getpid()) {
            size_t size = 0;
            char *text = surroundings(all[i].pid, &size);
            found = text && memmem(text, size, mark, mark_size) != NULL;
            free(text);
        }
    }
    free(all);
    return found ? 1 : saw_agent ? 0 : -1;
}
