package cpp

import "strings"

// cLibrary holds the global names of C, POSIX and glibc headers.
var cLibrary = func() map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Fields(cMath) {
		for _, suffix := range []string{"", "f", "l", "f32", "f32x", "f64", "f64x", "f128"} {
			out[name+suffix] = true
		}
	}
	for _, name := range strings.Fields(cOther) {
		out[name] = true
	}
	return out
}()

const cMath = `acos acosh asin asinh atan atan2 atanh cabs cacos cacosh canonicalize carg casin casinh catan catanh
cbrt ccos ccosh ceil cexp cimag clog clog10 conj copysign cos cosh cpow cproj creal csin csinh csqrt
ctan ctanh drem erf erfc exp exp10 exp2 expm1 fabs fdim finite floor fma fmax fmaximum fmaxmag fmin
fminimum fminmag fmod frexp fromfp fromfpx gamma getpayload hypot ilogb isinf isnan j0 j1 jn ldexp
lgamma llogb llrint llround log log10 log1p log2 logb lrint lround modf nan nearbyint nextafter
nextdown nexttoward nextup pow remainder remquo rint round roundeven scalb scalbln scalbn setpayload
setpayloadsig significand sin sincos sinh sqrt tan tanh tgamma totalorder totalordermag trunc
ufromfp ufromfpx y0 y1 yn`

// Names with "_" are left out; linux and unix are macros.
const cOther = `linux unix
a64l abort abs accept accept4 access acct adjtime alarm alloca arc4random asctime asprintf atexit
atof atoi atol atoll basename bcmp bcopy bind bindtextdomain brk bsearch btowc bzero c16rtomb
c32rtomb c8rtomb calloc chdir chmod chown chroot clearenv clearerr clock clone close closefrom
cmsghdr confstr connect creat creat64 crypt ctermid ctime cuserid daddl daemon daylight dcgettext
dcngettext ddivl dfmal dgettext difftime div dmull dngettext dprintf drand48 dsqrtl dsubl dup dup2
dup3 duplocale dysize eaccess ecvt endusershell environ erand48 euidaccess execl execle execlp execv
execve execveat execvp execvpe exit f32addf128 f32addf32x f32addf64 f32addf64x f32divf128 f32divf32x
f32divf64 f32divf64x f32fmaf128 f32fmaf32x f32fmaf64 f32fmaf64x f32mulf128 f32mulf32x f32mulf64
f32mulf64x f32sqrtf128 f32sqrtf32x f32sqrtf64 f32sqrtf64x f32subf128 f32subf32x f32subf64 f32subf64x
f32xaddf128 f32xaddf64 f32xaddf64x f32xdivf128 f32xdivf64 f32xdivf64x f32xfmaf128 f32xfmaf64
f32xfmaf64x f32xmulf128 f32xmulf64 f32xmulf64x f32xsqrtf128 f32xsqrtf64 f32xsqrtf64x f32xsubf128
f32xsubf64 f32xsubf64x f64addf128 f64addf64x f64divf128 f64divf64x f64fmaf128 f64fmaf64x f64mulf128
f64mulf64x f64sqrtf128 f64sqrtf64x f64subf128 f64subf64x f64xaddf128 f64xdivf128 f64xfmaf128
f64xmulf128 f64xsqrtf128 f64xsubf128 faccessat fadd faddl fallocate fallocate64 fchdir fchmod
fchmodat fchown fchownat fclose fcloseall fcntl fcntl64 fcvt fdatasync fdiv fdivl fdopen
feclearexcept fedisableexcept feenableexcept fegetenv fegetexcept fegetexceptflag fegetmode
fegetround feholdexcept feof feraiseexcept ferror fesetenv fesetexcept fesetexceptflag fesetmode
fesetround fetestexcept fetestexceptflag feupdateenv fexecve fflush ffma ffmal ffs ffsl ffsll fgetc
fgetpos fgetpos64 fgets fgetwc fgetws fileno flock flock64 flockfile fmemopen fmul fmull fopen
fopen64 fopencookie fork fpathconf fpclassify fprintf fputc fputs fputwc fputws fread free
freelocale freopen freopen64 fscanf fseek fseeko fseeko64 fsetpos fsetpos64 fsqrt fsqrtl fstat
fstat64 fstatat fstatat64 fsub fsubl fsync ftell ftello ftello64 ftruncate ftruncate64 ftrylockfile
funlockfile futimens futimes futimesat fwide fwprintf fwrite fwscanf gcvt getc getchar getcpu getcwd
getdate getdelim getdomainname getdtablesize getegid getentropy getenv geteuid getgid getgroups
gethostid gethostname getitimer getline getloadavg getlogin getopt getpagesize getpass getpeername
getpgid getpgrp getpid getppid getpt getresgid getresuid getsid getsockname getsockopt getsubopt
gettext gettid gettimeofday getuid getumask getusershell getw getwc getwchar getwd gmtime grantpt
gsignal imaxabs imaxdiv index initstate iovec isalnum isalpha isascii isatty isblank iscanonical
iscntrl isctype isdigit iseqsig isfdtype isfinite isgraph isgreater isgreaterequal isless
islessequal islessgreater islower isnormal isprint ispunct issignaling isspace isunordered isupper
iswalnum iswalpha iswblank iswcntrl iswctype iswdigit iswgraph iswlower iswprint iswpunct iswspace
iswupper iswxdigit isxdigit iszero itimerspec itimerval jrand48 kill killpg l64a labs lchmod lchown
lcong48 lconv ldiv lerp linger link linkat listen llabs lldiv localeconv localtime lockf lockf64
longjmp lrand48 lseek lseek64 lstat lstat64 lutimes madvise malloc mblen mbrlen mbrtoc16 mbrtoc32
mbrtoc8 mbrtowc mbsinit mbsnrtowcs mbsrtowcs mbstowcs mbtowc memccpy memchr memcmp memcpy memfrob
memmem memmove mempcpy memrchr memset mincore mkdir mkdirat mkdtemp mkfifo mkfifoat mknod mknodat
mkostemp mkostemp64 mkostemps mkostemps64 mkstemp mkstemp64 mkstemps mkstemps64 mktemp mktime mlock
mlock2 mlockall mmap mmap64 mmsghdr mprotect mrand48 mremap msghdr msync munlock munlockall munmap
nanosleep newlocale ngettext nice nrand48 obstack open open64 openat openat64 optarg opterr optind
optopt osockaddr pathconf pause pclose perror pipe pipe2 popen pread pread64 printf profil pselect
psiginfo psignal ptsname putc putchar putenv puts putw putwc putwchar pwrite pwrite64 qecvt qfcvt
qgcvt qsort raise rand random rawmemchr read readahead readlink readlinkat realloc reallocarray
realpath recv recvfrom recvmmsg recvmsg remove rename renameat renameat2 revoke rewind rindex rmdir
rpmatch rusage sbrk scanf seed48 select send sendmmsg sendmsg sendto setbuf setbuffer setdomainname
setegid setenv seteuid setgid sethostid sethostname setitimer setjmp setlinebuf setlocale setlogin
setns setpgid setpgrp setregid setresgid setresuid setreuid setsid setsockopt setstate settimeofday
setuid setusershell setvbuf shutdown sigaction sigaddset sigaltstack sigandset sigblock sigcontext
sigdelset sigemptyset sigevent sigfillset siggetmask sighold sigignore siginterrupt sigisemptyset
sigismember siglongjmp signal signbit signgam sigorset sigpause sigpending sigprocmask sigqueue
sigrelse sigreturn sigset sigsetmask sigstack sigsuspend sigtimedwait sigval sigwait sigwaitinfo
sleep snprintf sockaddr sockatmark socket socketpair splice sprintf srand srand48 srandom sscanf
ssignal stat stat64 statx stpcpy stpncpy strcasecmp strcasestr strcat strchr strchrnul strcmp
strcoll strcpy strcspn strdup strerror strfromd strfromf strfromf128 strfromf32 strfromf32x
strfromf64 strfromf64x strfroml strfry strftime strlcat strlcpy strlen strncasecmp strncat strncmp
strncpy strndup strnlen strpbrk strptime strrchr strsep strsignal strspn strstr strtod strtof
strtof128 strtof32 strtof32x strtof64 strtof64x strtoimax strtok strtol strtold strtoll strtoq
strtoul strtoull strtoumax strtouq strverscmp strxfrm swab swprintf swscanf symlink symlinkat sync
syncfs syscall sysconf system tcgetpgrp tcsetpgrp tee tempnam textdomain tgkill time timegm
timelocal timespec timeval timex timezone tm tmpfile tmpfile64 tmpnam toascii tolower toupper
towctrans towlower towupper truncate truncate64 ttyname ttyslot tzname tzset ualarm ucred uint ulong
umask ungetc ungetwc unlink unlinkat unlockpt unsetenv unshare uselocale ushort usleep utimensat
utimes valloc vasprintf vdprintf vfork vfprintf vfscanf vfwprintf vfwscanf vhangup vmsplice vprintf
vscanf vsnprintf vsprintf vsscanf vswprintf vswscanf vwprintf vwscanf wait wait3 wait4 waitid
waitpid wcpcpy wcpncpy wcrtomb wcscasecmp wcscat wcschr wcschrnul wcscmp wcscoll wcscpy wcscspn
wcsdup wcsftime wcslcat wcslcpy wcslen wcsncasecmp wcsncat wcsncmp wcsncpy wcsnlen wcsnrtombs
wcspbrk wcsrchr wcsrtombs wcsspn wcsstr wcstod wcstof wcstof128 wcstof32 wcstof32x wcstof64
wcstof64x wcstoimax wcstok wcstol wcstold wcstoll wcstombs wcstoq wcstoul wcstoull wcstoumax wcstouq
wcswcs wcswidth wcsxfrm wctob wctomb wctrans wctype wcwidth wmemchr wmemcmp wmemcpy wmemmove
wmempcpy wmemset wprintf write wscanf`
