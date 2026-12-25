//go:build darwin

package terminal

/*
#include <pthread.h>
#include <stdint.h>
void *objc_autoreleasePoolPush(void);
void  objc_autoreleasePoolPop(void *pool);
static uintptr_t current_thread(void) { return (uintptr_t)pthread_self(); }
*/
import "C"

func drainPool(fn func()) {
	pool := C.objc_autoreleasePoolPush()
	defer C.objc_autoreleasePoolPop(pool)
	fn()
}

func currentThread() uintptr { return uintptr(C.current_thread()) }
