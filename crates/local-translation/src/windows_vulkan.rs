use std::ffi::{c_char, c_void};
use std::sync::OnceLock;
use windows_sys::Win32::Foundation::FreeLibrary;
use windows_sys::Win32::System::LibraryLoader::{
    GetProcAddress, LoadLibraryExW, LOAD_LIBRARY_SEARCH_SYSTEM32,
};

type VulkanFunction = Option<unsafe extern "system" fn()>;
type GetProcAddr = unsafe extern "system" fn(*mut c_void, *const c_char) -> VulkanFunction;
type GetPhysicalDeviceFeatures2 = unsafe extern "system" fn(*mut c_void, *mut c_void);
type CmdCopyBuffer =
    unsafe extern "system" fn(*mut c_void, *mut c_void, *mut c_void, u32, *const c_void);

struct VulkanLoader {
    instance: GetProcAddr,
    device: GetProcAddr,
    physical_device_features: GetPhysicalDeviceFeatures2,
    copy_buffer: CmdCopyBuffer,
}

impl VulkanLoader {
    #[allow(unsafe_code)]
    fn load() -> Option<Self> {
        // 安全：固定名称以零结尾，并且仅在系统目录查找模块。
        let module = unsafe {
            LoadLibraryExW(
                windows_sys::w!("vulkan-1.dll"),
                std::ptr::null_mut(),
                LOAD_LIBRARY_SEARCH_SYSTEM32,
            )
        };
        if module.is_null() {
            return None;
        }
        // 安全：这四个 Vulkan 导出使用系统调用约定。成功时保留模块引用供 GGML 分派表使用。
        // 缺少任一导出则在初始化前整体禁用 Vulkan，并释放刚取得的加载引用。
        unsafe {
            let lookup = |name: &std::ffi::CStr| GetProcAddress(module, name.as_ptr().cast());
            match (
                lookup(c"vkGetInstanceProcAddr"),
                lookup(c"vkGetDeviceProcAddr"),
                lookup(c"vkGetPhysicalDeviceFeatures2"),
                lookup(c"vkCmdCopyBuffer"),
            ) {
                (Some(instance), Some(device), Some(features), Some(copy_buffer)) => Some(Self {
                    instance: std::mem::transmute::<_, GetProcAddr>(instance),
                    device: std::mem::transmute::<_, GetProcAddr>(device),
                    physical_device_features: std::mem::transmute::<_, GetPhysicalDeviceFeatures2>(
                        features,
                    ),
                    copy_buffer: std::mem::transmute::<_, CmdCopyBuffer>(copy_buffer),
                }),
                _ => {
                    FreeLibrary(module);
                    None
                }
            }
        }
    }

    fn system() -> Option<&'static Self> {
        static LOADER: OnceLock<Option<VulkanLoader>> = OnceLock::new();
        LOADER.get_or_init(Self::load).as_ref()
    }
}

// 静态 GGML 先通过这个入口初始化 Vulkan 分派表，发现系统加载器不可用时只保留 CPU。
#[allow(unsafe_code)]
#[unsafe(no_mangle)]
unsafe extern "system" fn vkGetInstanceProcAddr(
    instance: *mut c_void,
    name: *const c_char,
) -> VulkanFunction {
    // 安全：GGML 按 Vulkan ABI 传入实例句柄与以零结尾的函数字符串。
    unsafe { VulkanLoader::system().and_then(|loader| (loader.instance)(instance, name)) }
}

#[allow(unsafe_code)]
#[unsafe(no_mangle)]
unsafe extern "system" fn vkGetDeviceProcAddr(
    device: *mut c_void,
    name: *const c_char,
) -> VulkanFunction {
    // 安全：GGML 按 Vulkan ABI 传入已初始化的设备和以零结尾的函数字符串。
    unsafe { VulkanLoader::system().and_then(|loader| (loader.device)(device, name)) }
}

#[allow(unsafe_code)]
#[unsafe(no_mangle)]
unsafe extern "system" fn vkGetPhysicalDeviceFeatures2(device: *mut c_void, features: *mut c_void) {
    if let Some(loader) = VulkanLoader::system() {
        // 安全：GGML 在初始化分派表后传入物理设备和有效的 Vulkan 功能结构。
        unsafe { (loader.physical_device_features)(device, features) }
    }
}

#[allow(unsafe_code)]
#[unsafe(no_mangle)]
unsafe extern "system" fn vkCmdCopyBuffer(
    command: *mut c_void,
    source: *mut c_void,
    destination: *mut c_void,
    region_count: u32,
    regions: *const c_void,
) {
    if let Some(loader) = VulkanLoader::system() {
        // 安全：GGML 在初始化分派表后传入有效的 Vulkan 句柄和 region_count 项复制区域。
        unsafe { (loader.copy_buffer)(command, source, destination, region_count, regions) }
    }
}
