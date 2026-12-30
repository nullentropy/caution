//go:build darwin

package terminal

/*
void *objc_autoreleasePoolPush(void);
void  objc_autoreleasePoolPop(void *pool);
*/
import "C"

func drainPool(fn func()) {
	pool := C.objc_autoreleasePoolPush()
	defer C.objc_autoreleasePoolPop(pool)
	fn()
}
