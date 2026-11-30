//! Extension methods host-api registers itself (`Origin::HostApiExt`), one file per settings domain. Each domain file registers its methods from its own `register_all`.

mod account;
pub(crate) mod dictionary;
mod input;
mod providers;
mod skin;
pub(crate) mod support;

/// Register every domain's extension methods; called once from `dispatch::ensure_initialized`.
pub(crate) fn register_all() {
    input::register_all();
    providers::register_all();
    skin::register_all();
    dictionary::register_all();
    account::register_all();
    support::register_all();
}
