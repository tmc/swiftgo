// Observation only. Compiled into the instrumented core image without coverage.
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <string.h>

int __llvm_profile_write_file(void);
void __llvm_profile_reset_counters(void);
void __llvm_profile_set_filename(const char *);

__attribute__((visibility("default")))
int native_reach_start(const char *filename) {
  __llvm_profile_set_filename(filename);
  __llvm_profile_reset_counters();
  return 0;
}

__attribute__((visibility("default")))
int native_reach_flush(void) {
  return __llvm_profile_write_file();
}

__attribute__((visibility("default")))
const char *native_reach_image(const void *symbol) {
  Dl_info info;
  return dladdr(symbol, &info) ? info.dli_fname : NULL;
}

__attribute__((visibility("default")))
int native_reach_images(void) {
  int cores = 0;
  for (uint32_t i = 0; i < _dyld_image_count(); i++) {
    const char *name = _dyld_get_image_name(i);
    if (strstr(name, "libswiftCore.dylib")) cores++;
    fprintf(stderr, "native-reach-image: %s\n", name);
  }
  return cores;
}
