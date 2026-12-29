package cpp

import (
	"path"
	"strings"
)

// systemHeaders are the C and POSIX headers, without ".h".
const systemHeaders = `a.out aio aliases alloca ar argp argz arpa/ftp arpa/inet arpa/nameser arpa/nameser_compat
arpa/telnet arpa/tftp assert byteswap complex cpio ctype cxxabi dirent dlfcn elf endian envz err
errno error execinfo fcntl features features-time64 fenv float fmtmsg fnmatch fpu_control fstab fts
ftw gconv getopt glob gnu-versions gnu/lib-names gnu/lib-names-64 gnu/libc-version gnu/stubs
gnu/stubs-64 grp gshadow iconv ieee754 ifaddrs inttypes iso646 langinfo lastlog libgen libintl
limits link locale malloc math mcheck memory mntent monetary mqueue net/ethernet net/if net/if_arp
net/if_packet net/if_ppp net/if_shaper net/if_slip net/ppp-comp net/ppp_defs net/route netash/ash
netatalk/at netax25/ax25 netdb neteconet/ec netinet/ether netinet/icmp6 netinet/if_ether
netinet/if_fddi netinet/if_tr netinet/igmp netinet/in netinet/in_systm netinet/ip netinet/ip6
netinet/ip_icmp netinet/tcp netinet/udp netipx/ipx netiucv/iucv netpacket/packet netrom/netrom
netrose/rose nfs/nfs nl_types nss obstack paths poll printf proc_service protocols/routed
protocols/rwhod protocols/talkd protocols/timed pthread pty pwd re_comp regex regexp resolv
rpc/netdb sched scsi/scsi scsi/scsi_ioctl scsi/sg search semaphore setjmp sgtty shadow signal spawn
stab stdalign stdarg stdatomic stdbit stdbool stdc-predef stddef stdint stdio stdio_ext stdlib
stdnoreturn string strings sys/acct sys/auxv sys/bitypes sys/cdefs sys/debugreg sys/dir sys/elf
sys/epoll sys/errno sys/eventfd sys/fanotify sys/fcntl sys/file sys/fsuid sys/gmon sys/gmon_out
sys/inotify sys/io sys/ioctl sys/ipc sys/kd sys/klog sys/mman sys/mount sys/msg sys/mtio sys/param
sys/pci sys/perm sys/personality sys/pidfd sys/platform/x86 sys/poll sys/prctl sys/procfs sys/profil
sys/ptrace sys/queue sys/quota sys/random sys/raw sys/reboot sys/reg sys/resource sys/rseq
sys/select sys/sem sys/sendfile sys/shm sys/signal sys/signalfd sys/single_threaded sys/socket
sys/socketvar sys/soundcard sys/stat sys/statfs sys/statvfs sys/swap sys/syscall sys/sysinfo
sys/syslog sys/sysmacros sys/termios sys/time sys/timeb sys/timerfd sys/times sys/timex sys/ttychars
sys/ttydefaults sys/types sys/ucontext sys/uio sys/un sys/unistd sys/user sys/utsname sys/vfs
sys/vlimit sys/vm86 sys/vt sys/wait sys/xattr syscall sysexits syslog tar termio termios tgmath
thread_db threads time ttyent uchar ucontext ulimit unistd unwind utime utmp utmpx values varargs
wait wchar wctype wordexp`

var isSystemHeader = func() map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Fields(systemHeaders) {
		out[name] = true
	}
	return out
}()

// shadows reports a header that -I would find before the system's.
func shadows(name string) bool {
	dir := path.Dir(name)
	// Their contents differ by architecture.
	return isSystemHeader[name] || dir == "bits" || dir == "asm"
}
