// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package syscall

import (
	"sync"
	"unsafe"
)

// A program of the engine's has the engine's output (1) and errors (2),
// and its files are the engine's (engine_godot.go): a path is what the
// engine's FileAccess takes, the project's (res://) and the user's
// (user://) besides the system's own. A file has a size and the time it
// was written, and no owner, permissions or links.

// hostWrite is the engine's write (runtime/os_godot.go), pushed via linkname.
//
//go:linkname hostWrite
//go:noescape
func hostWrite(fd uintptr, p unsafe.Pointer, n uintptr) uintptr

const (
	UTIME_OMIT = -0x2
)

// A file is an open file or directory of the engine's.
type file struct {
	mu      sync.Mutex // held for a call of the object's
	path    string
	object  variant // the FileAccess, nil for a directory
	address uintptr // its object
	append  bool
	dir     bool
	entries []string // of a directory, once read
	next    int      // the entry to read
}

var (
	filesMu sync.Mutex
	files   = map[int]*file{}
	fileFD  = 3
)

func newFD(f *file) int {
	filesMu.Lock()
	defer filesMu.Unlock()
	fd := fileFD
	fileFD++
	files[fd] = f
	return fd
}

func fdFile(fd int) (*file, error) {
	filesMu.Lock()
	defer filesMu.Unlock()
	f := files[fd]
	if f == nil {
		return nil, EBADF
	}
	return f, nil
}

// enginePath is the path as the engine has it: the two slashes of the
// project's and the user's files are there if cleaning the path
// (path/filepath) left one.
func enginePath(path string) string {
	for _, scheme := range [...]string{"res:/", "user:/"} {
		if len(path) >= len(scheme) && path[:len(scheme)] == scheme && (len(path) == len(scheme) || path[len(scheme)] != '/') {
			return scheme + "/" + path[len(scheme):]
		}
	}
	return path
}

// The flags of the engine's FileAccess.open.
const (
	gdFileRead      = 1
	gdFileWrite     = 2 // (the file is made, or emptied)
	gdFileReadWrite = 3
	gdFileWriteRead = 7 // (the file is made, or emptied)
)

func isDir(path string) bool {
	return static("DirAccess", "dir_exists_absolute", variantString(path)).bool()
}

func isFile(path string) bool {
	return static("FileAccess", "file_exists", variantString(path)).bool()
}

// openFile opens a file of the engine's. engineStatic is held.
func openFile(path string, flags int64) (variant, error) {
	f := static("FileAccess", "open", variantString(path), variantInt(flags))
	if f.object() == 0 {
		f.free()
		if err := engineErrno(static("FileAccess", "get_open_error").int()); err != nil {
			return variant{}, err
		}
		return variant{}, EIO
	}
	return f, nil
}

func Open(path string, openmode int, perm uint32) (int, error) {
	if !engine() {
		return 0, ENOSYS
	}
	path = enginePath(path)
	engineStatic.Lock()
	defer engineStatic.Unlock()
	access := openmode & (O_RDONLY | O_WRONLY | O_RDWR)
	if isDir(path) {
		if access != O_RDONLY {
			return 0, EISDIR
		}
		return newFD(&file{path: path, dir: true}), nil
	}
	var flags int64
	switch exists := isFile(path); {
	case !exists && openmode&O_CREATE == 0:
		return 0, ENOENT
	case exists && openmode&(O_CREATE|O_EXCL) == O_CREATE|O_EXCL:
		return 0, EEXIST
	case !exists || openmode&O_TRUNC != 0 && access != O_RDONLY:
		flags = gdFileWriteRead
		if access == O_WRONLY {
			flags = gdFileWrite
		}
	case access == O_RDONLY:
		flags = gdFileRead
	default:
		flags = gdFileReadWrite
	}
	object, err := openFile(path, flags)
	if err != nil {
		return 0, err
	}
	return newFD(&file{path: path, object: object, address: object.object(), append: openmode&O_APPEND != 0}), nil
}

func Close(fd int) error {
	filesMu.Lock()
	f := files[fd]
	delete(files, fd)
	filesMu.Unlock()
	if f == nil {
		if fd >= 0 && fd <= 2 {
			return nil
		}
		return EBADF
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.dir {
		f.object.call("close").free()
		f.object.free()
		f.object, f.address = variant{}, 0
	}
	return nil
}

func CloseOnExec(fd int) {}

func Mkdir(path string, perm uint32) error {
	if !engine() {
		return ENOSYS
	}
	path = enginePath(path)
	engineStatic.Lock()
	defer engineStatic.Unlock()
	if isDir(path) || isFile(path) {
		return EEXIST
	}
	return engineErrno(static("DirAccess", "make_dir_absolute", variantString(path)).int())
}

func ReadDirent(fd int, buf []byte) (int, error) {
	f, err := fdFile(fd)
	if err != nil {
		return 0, err
	}
	if !f.dir {
		return 0, EINVAL
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.entries == nil {
		engineStatic.Lock()
		dirs := static("DirAccess", "get_directories_at", variantString(f.path))
		names := static("DirAccess", "get_files_at", variantString(f.path))
		f.entries = append(dirs.strings(), names.strings()...)
		dirs.free()
		names.free()
		engineStatic.Unlock()
		if f.entries == nil {
			f.entries = []string{}
		}
	}
	n := 0
	for f.next < len(f.entries) {
		entry := f.entries[f.next]
		if len(entry) > 255 {
			entry = entry[:255]
		}
		l := 2 + len(entry)
		if l > len(buf) {
			break
		}
		buf[0] = byte(l)
		buf[1] = byte(l >> 8)
		copy(buf[2:], entry)
		buf = buf[l:]
		n += l
		f.next++
	}
	return n, nil
}

func Stat(path string, st *Stat_t) error {
	if !engine() {
		return ENOSYS
	}
	path = enginePath(path)
	engineStatic.Lock()
	defer engineStatic.Unlock()
	if isDir(path) {
		*st = Stat_t{Mode: S_IFDIR | 0o755, Nlink: 1}
		return nil
	}
	if !isFile(path) {
		return ENOENT
	}
	*st = Stat_t{Mode: S_IFREG | 0o644, Nlink: 1}
	st.Mtime = static("FileAccess", "get_modified_time", variantString(path)).int()
	st.Atime, st.Ctime = st.Mtime, st.Mtime
	if object, err := openFile(path, gdFileRead); err == nil {
		st.Size = object.call("get_length").int()
		object.call("close").free()
		object.free()
	}
	return nil
}

func Lstat(path string, st *Stat_t) error { return Stat(path, st) }

func Fstat(fd int, st *Stat_t) error {
	if fd >= 0 && fd <= 2 {
		*st = Stat_t{Mode: S_IFCHR | 0o600}
		return nil
	}
	f, err := fdFile(fd)
	if err != nil {
		return err
	}
	if f.dir {
		*st = Stat_t{Mode: S_IFDIR | 0o755, Nlink: 1}
		return nil
	}
	*st = Stat_t{Mode: S_IFREG | 0o644, Nlink: 1}
	f.mu.Lock()
	st.Size = f.object.call("get_length").int()
	f.mu.Unlock()
	engineStatic.Lock()
	st.Mtime = static("FileAccess", "get_modified_time", variantString(f.path)).int()
	engineStatic.Unlock()
	st.Atime, st.Ctime = st.Mtime, st.Mtime
	return nil
}

func remove(path string, dir bool) error {
	if !engine() {
		return ENOSYS
	}
	path = enginePath(path)
	engineStatic.Lock()
	defer engineStatic.Unlock()
	switch {
	case isDir(path):
		if !dir {
			return EISDIR
		}
	case !isFile(path):
		return ENOENT
	case dir:
		return ENOTDIR
	}
	if err := engineErrno(static("DirAccess", "remove_absolute", variantString(path)).int()); err != nil {
		if dir {
			return ENOTEMPTY
		}
		return err
	}
	return nil
}

func Unlink(path string) error { return remove(path, false) }

func Rmdir(path string) error { return remove(path, true) }

func Chmod(path string, mode uint32) error { return ENOSYS }

func Fchmod(fd int, mode uint32) error { return ENOSYS }

func Chown(path string, uid, gid int) error { return ENOSYS }

func Fchown(fd int, uid, gid int) error { return ENOSYS }

func Lchown(path string, uid, gid int) error { return ENOSYS }

func UtimesNano(path string, ts []Timespec) error { return ENOSYS }

func Rename(from, to string) error {
	if !engine() {
		return ENOSYS
	}
	from, to = enginePath(from), enginePath(to)
	engineStatic.Lock()
	defer engineStatic.Unlock()
	if !isFile(from) && !isDir(from) {
		return ENOENT
	}
	return engineErrno(static("DirAccess", "rename_absolute", variantString(from), variantString(to)).int())
}

func Truncate(path string, length int64) error {
	fd, err := Open(path, O_RDWR, 0)
	if err != nil {
		return err
	}
	defer Close(fd)
	return Ftruncate(fd, length)
}

func Ftruncate(fd int, length int64) error {
	f, err := fdFile(fd)
	if err != nil {
		return err
	}
	if f.dir {
		return EISDIR
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return engineErrno(f.object.call("resize", variantInt(length)).int())
}

func Getcwd(buf []byte) (n int, err error) {
	if len(buf) < 2 {
		return 0, EINVAL
	}
	buf[0], buf[1] = '/', 0
	return 2, nil
}

func Chdir(path string) (err error) { return ENOSYS }

func Fchdir(fd int) error { return ENOSYS }

func Readlink(path string, buf []byte) (n int, err error) { return 0, ENOSYS }

func Link(path, link string) error { return ENOSYS }

func Symlink(path, link string) error { return ENOSYS }

func Fsync(fd int) error {
	f, err := fdFile(fd)
	if err != nil || f.dir {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.object.call("flush").free()
	return nil
}

func Read(fd int, b []byte) (int, error) {
	if fd == 0 {
		return 0, nil // the end: there is no input
	}
	f, err := fdFile(fd)
	if err != nil {
		return 0, err
	}
	if f.dir {
		return 0, EISDIR
	}
	if len(b) == 0 {
		return 0, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.address == 0 {
		return 0, EBADF
	}
	return int(gd_file_access_read(f.address, unsafe.Pointer(&b[0]), int64(len(b)))), nil
}

func Write(fd int, b []byte) (int, error) {
	if fd == 1 || fd == 2 {
		if len(b) == 0 {
			return 0, nil
		}
		return int(hostWrite(uintptr(fd), unsafe.Pointer(&b[0]), uintptr(len(b)))), nil
	}
	f, err := fdFile(fd)
	if err != nil {
		return 0, err
	}
	if f.dir {
		return 0, EISDIR
	}
	if len(b) == 0 {
		return 0, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.address == 0 {
		return 0, EBADF
	}
	if f.append {
		f.object.call("seek_end").free()
	}
	gd_file_access_write(f.address, unsafe.Pointer(&b[0]), int64(len(b)))
	if err := engineErrno(f.object.call("get_error").int()); err != nil {
		return 0, err
	}
	return len(b), nil
}

// at has the file read or written at an offset, which leaves where it
// is read and written next as it was.
func at(fd int, offset int64, do func(f *file) (int, error)) (int, error) {
	f, err := fdFile(fd)
	if err != nil {
		return 0, err
	}
	if f.dir {
		return 0, EISDIR
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.address == 0 {
		return 0, EBADF
	}
	was := f.object.call("get_position")
	f.object.call("seek", variantInt(offset)).free()
	n, err := do(f)
	f.object.call("seek", was).free()
	return n, err
}

func Pread(fd int, b []byte, offset int64) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	return at(fd, offset, func(f *file) (int, error) {
		return int(gd_file_access_read(f.address, unsafe.Pointer(&b[0]), int64(len(b)))), nil
	})
}

func Pwrite(fd int, b []byte, offset int64) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	return at(fd, offset, func(f *file) (int, error) {
		gd_file_access_write(f.address, unsafe.Pointer(&b[0]), int64(len(b)))
		if err := engineErrno(f.object.call("get_error").int()); err != nil {
			return 0, err
		}
		return len(b), nil
	})
}

func Seek(fd int, offset int64, whence int) (int64, error) {
	f, err := fdFile(fd)
	if err != nil {
		return 0, ESPIPE
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dir {
		if offset != 0 || whence != 0 {
			return 0, EINVAL
		}
		f.next, f.entries = 0, nil
		return 0, nil
	}
	if f.address == 0 {
		return 0, EBADF
	}
	switch whence {
	case 0:
	case 1:
		offset += f.object.call("get_position").int()
	case 2:
		offset += f.object.call("get_length").int()
	default:
		return 0, EINVAL
	}
	if offset < 0 {
		return 0, EINVAL
	}
	f.object.call("seek", variantInt(offset)).free()
	return offset, nil
}

func Dup(fd int) (int, error) { return 0, ENOSYS }

func Dup2(fd, newfd int) error { return ENOSYS }

func Pipe(fd []int) error { return ENOSYS }
