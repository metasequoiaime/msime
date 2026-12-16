use crate::Error;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(crate) enum InferenceDevice {
    Cpu,
    Gpu,
    CpuFallback,
}

/// 权重或初始上下文的 GPU 加载失败时仅重试一次，取消与超时直接交还给调用方。
pub(crate) fn load_with_cpu_fallback<T>(
    supports_gpu: bool,
    mut load: impl FnMut(InferenceDevice) -> Result<T, Error>,
) -> Result<T, Error> {
    if supports_gpu {
        match load(InferenceDevice::Gpu) {
            Err(Error::Unavailable) => return load(InferenceDevice::CpuFallback),
            result => return result,
        }
    }
    load(InferenceDevice::Cpu)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn gpu_failure_loads_once_on_cpu() {
        let mut attempts = Vec::new();
        let loaded = load_with_cpu_fallback(true, |device| {
            attempts.push(device);
            match device {
                InferenceDevice::Gpu => Err(Error::Unavailable),
                InferenceDevice::CpuFallback => Ok(device),
                InferenceDevice::Cpu => panic!("should preserve the explicit fallback mode"),
            }
        });
        assert_eq!(loaded, Ok(InferenceDevice::CpuFallback));
        assert_eq!(
            attempts,
            [InferenceDevice::Gpu, InferenceDevice::CpuFallback]
        );
    }

    #[test]
    fn gpu_success_and_interrupted_gpu_load_do_not_load_on_cpu() {
        for expected in [Ok(()), Err(Error::Cancelled), Err(Error::Timeout)] {
            let actual = load_with_cpu_fallback(true, |device| {
                assert_eq!(device, InferenceDevice::Gpu);
                expected
            });
            assert_eq!(actual, expected);
        }
    }

    #[test]
    fn missing_gpu_loads_only_on_cpu_and_propagates_failure() {
        let mut attempts = 0;
        let loaded = load_with_cpu_fallback(false, |device| {
            assert_eq!(device, InferenceDevice::Cpu);
            attempts += 1;
            Err::<(), _>(Error::Unavailable)
        });
        assert_eq!(loaded, Err(Error::Unavailable));
        assert_eq!(attempts, 1);
    }
}
