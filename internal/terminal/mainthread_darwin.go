//go:build darwin

package terminal

/*
#include <pthread.h>
*/
import "C"

func onMainThread() bool { return C.pthread_main_np() != 0 }
