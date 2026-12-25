// A folder nobody else can read, in a place others may write to.

#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

// Makes `path`, or takes the one there if it is the user's own folder and no link, which `mkdir` and the
// checks on what was opened, not on its name, make sure of. Gives 0 if it can't be used.
uint32_t nova_desk_private_dir(const uint8_t *p, uint64_t n) {
    char path[4096];
    if (n == 0 || n >= sizeof path || memchr(p, 0, n)) return 0;
    memcpy(path, p, n);
    path[n] = 0;
    if (mkdir(path, 0700) != 0 && errno != EEXIST) return 0;
    int fd = open(path, O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC);
    if (fd < 0) return 0;
    struct stat st;
    int ok = fstat(fd, &st) == 0 && st.st_uid == geteuid() && ((st.st_mode & 07777) == 0700 || fchmod(fd, 0700) == 0);
    close(fd);
    return ok ? 1 : 0;
}
