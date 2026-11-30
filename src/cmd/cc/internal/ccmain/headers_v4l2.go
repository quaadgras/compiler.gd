// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

// What of <linux/videodev2.h> a program that captures frames uses: the
// kernel's structures, at their sizes, and the numbers of the requests
// that take them.
func init() {
	sysHeaders["linux/videodev2.h"] = `#ifndef __CC_LINUX_VIDEODEV2_H
#define __CC_LINUX_VIDEODEV2_H
#include <stdint.h>
#include <sys/ioctl.h>
#include <sys/time.h>
#ifdef __cplusplus
extern "C" {
#endif
#define __CC_V4L2_FOURCC(a, b, c, d) ((uint32_t)(a) | (uint32_t)(b) << 8 | (uint32_t)(c) << 16 | (uint32_t)(d) << 24)
#define v4l2_fourcc(a, b, c, d) __CC_V4L2_FOURCC(a, b, c, d)
#define V4L2_PIX_FMT_YUYV __CC_V4L2_FOURCC('Y', 'U', 'Y', 'V')
#define V4L2_PIX_FMT_YYUV __CC_V4L2_FOURCC('Y', 'Y', 'U', 'V')
#define V4L2_PIX_FMT_YVYU __CC_V4L2_FOURCC('Y', 'V', 'Y', 'U')
#define V4L2_PIX_FMT_UYVY __CC_V4L2_FOURCC('U', 'Y', 'V', 'Y')
#define V4L2_PIX_FMT_VYUY __CC_V4L2_FOURCC('V', 'Y', 'U', 'Y')
#define V4L2_PIX_FMT_NV12 __CC_V4L2_FOURCC('N', 'V', '1', '2')
#define V4L2_PIX_FMT_RGB24 __CC_V4L2_FOURCC('R', 'G', 'B', '3')
#define V4L2_PIX_FMT_MJPEG __CC_V4L2_FOURCC('M', 'J', 'P', 'G')
#define V4L2_PIX_FMT_JPEG __CC_V4L2_FOURCC('J', 'P', 'E', 'G')
#define V4L2_CAP_VIDEO_CAPTURE 0x00000001
#define V4L2_CAP_READWRITE 0x01000000
#define V4L2_CAP_STREAMING 0x04000000
#define V4L2_CAP_DEVICE_CAPS 0x80000000
#define V4L2_CAP_TIMEPERFRAME 0x1000
enum v4l2_buf_type { V4L2_BUF_TYPE_VIDEO_CAPTURE = 1, V4L2_BUF_TYPE_VIDEO_OUTPUT = 2 };
enum v4l2_memory { V4L2_MEMORY_MMAP = 1, V4L2_MEMORY_USERPTR = 2 };
enum v4l2_field { V4L2_FIELD_ANY = 0, V4L2_FIELD_NONE = 1, V4L2_FIELD_INTERLACED = 4 };
enum v4l2_frmsizetypes { V4L2_FRMSIZE_TYPE_DISCRETE = 1, V4L2_FRMSIZE_TYPE_CONTINUOUS = 2, V4L2_FRMSIZE_TYPE_STEPWISE = 3 };
enum v4l2_frmivaltypes { V4L2_FRMIVAL_TYPE_DISCRETE = 1, V4L2_FRMIVAL_TYPE_CONTINUOUS = 2, V4L2_FRMIVAL_TYPE_STEPWISE = 3 };
struct v4l2_fract {
	uint32_t numerator, denominator;
};
struct v4l2_capability {
	uint8_t driver[16], card[32], bus_info[32];
	uint32_t version, capabilities, device_caps, reserved[3];
};
struct v4l2_fmtdesc {
	uint32_t index, type, flags;
	uint8_t description[32];
	uint32_t pixelformat, mbus_code, reserved[3];
};
struct v4l2_pix_format {
	uint32_t width, height, pixelformat, field, bytesperline, sizeimage, colorspace, priv, flags, ycbcr_enc, quantization, xfer_func;
};
struct v4l2_format {
	uint32_t type;
	union {
		struct v4l2_pix_format pix;
		uint8_t raw_data[200];
		uint64_t __align;
	} fmt;
};
struct v4l2_requestbuffers {
	uint32_t count, type, memory, capabilities;
	uint8_t flags, reserved[3];
};
struct v4l2_timecode {
	uint32_t type, flags;
	uint8_t frames, seconds, minutes, hours, userbits[4];
};
struct v4l2_buffer {
	uint32_t index, type, bytesused, flags, field;
	struct timeval timestamp;
	struct v4l2_timecode timecode;
	uint32_t sequence, memory;
	union {
		uint32_t offset;
		unsigned long userptr;
		int32_t fd;
	} m;
	uint32_t length, reserved2;
	int32_t request_fd;
};
struct v4l2_captureparm {
	uint32_t capability, capturemode;
	struct v4l2_fract timeperframe;
	uint32_t extendedmode, readbuffers, reserved[4];
};
struct v4l2_streamparm {
	uint32_t type;
	union {
		struct v4l2_captureparm capture;
		uint8_t raw_data[200];
	} parm;
};
struct v4l2_frmsize_discrete {
	uint32_t width, height;
};
struct v4l2_frmsize_stepwise {
	uint32_t min_width, max_width, step_width, min_height, max_height, step_height;
};
struct v4l2_frmsizeenum {
	uint32_t index, pixel_format, type;
	union {
		struct v4l2_frmsize_discrete discrete;
		struct v4l2_frmsize_stepwise stepwise;
	};
	uint32_t reserved[2];
};
struct v4l2_frmival_stepwise {
	struct v4l2_fract min, max, step;
};
struct v4l2_frmivalenum {
	uint32_t index, pixel_format, width, height, type;
	union {
		struct v4l2_fract discrete;
		struct v4l2_frmival_stepwise stepwise;
	};
	uint32_t reserved[2];
};
#define __CC_V4L2_IOC(dir, nr, type) ((unsigned long)(dir) << 30 | (unsigned long)sizeof(type) << 16 | 'V' << 8 | (nr))
#define VIDIOC_QUERYCAP __CC_V4L2_IOC(2, 0, struct v4l2_capability)
#define VIDIOC_ENUM_FMT __CC_V4L2_IOC(3, 2, struct v4l2_fmtdesc)
#define VIDIOC_G_FMT __CC_V4L2_IOC(3, 4, struct v4l2_format)
#define VIDIOC_S_FMT __CC_V4L2_IOC(3, 5, struct v4l2_format)
#define VIDIOC_REQBUFS __CC_V4L2_IOC(3, 8, struct v4l2_requestbuffers)
#define VIDIOC_QUERYBUF __CC_V4L2_IOC(3, 9, struct v4l2_buffer)
#define VIDIOC_QBUF __CC_V4L2_IOC(3, 15, struct v4l2_buffer)
#define VIDIOC_DQBUF __CC_V4L2_IOC(3, 17, struct v4l2_buffer)
#define VIDIOC_STREAMON __CC_V4L2_IOC(1, 18, int)
#define VIDIOC_STREAMOFF __CC_V4L2_IOC(1, 19, int)
#define VIDIOC_G_PARM __CC_V4L2_IOC(3, 21, struct v4l2_streamparm)
#define VIDIOC_S_PARM __CC_V4L2_IOC(3, 22, struct v4l2_streamparm)
#define VIDIOC_ENUM_FRAMESIZES __CC_V4L2_IOC(3, 74, struct v4l2_frmsizeenum)
#define VIDIOC_ENUM_FRAMEINTERVALS __CC_V4L2_IOC(3, 75, struct v4l2_frmivalenum)
#ifdef __cplusplus
}
#endif
#endif
`
}
