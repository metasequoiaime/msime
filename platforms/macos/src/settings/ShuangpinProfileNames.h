#pragma once
// Display names from MSIME-Apple b637828e15eafcb5e459edd270a962dd14517285.
#include <array>
#include <string_view>
namespace msime::mac {
inline constexpr std::array<const char *, 5> kShuangpinSchemaIdentifiers = {"xiaohe", "ziranma", "shoudao",
                                                                            "microsoft", "smart_abc"};
// 设置里不提供选择、但会随设置同步过来的内置方案：键位提示和方案名要照它们自己的表显示。
inline constexpr std::array<const char *, 4> kSyncedShuangpinSchemaIdentifiers = {"sogou", "jiajia", "ziguang",
                                                                                  "guobiao"};

inline const char *NormalizeShuangpinSchema(std::string_view name)
{
    for (const char *identifier : kShuangpinSchemaIdentifiers)
    {
        if (name == identifier)
        {
            return identifier;
        }
    }
    for (const char *identifier : kSyncedShuangpinSchemaIdentifiers)
    {
        if (name == identifier)
        {
            return identifier;
        }
    }
    return kShuangpinSchemaIdentifiers.front();
}

inline const char *ShuangpinSchemaTitle(std::string_view name)
{
    const std::string_view identifier = NormalizeShuangpinSchema(name);
    if (identifier == "ziranma")
    {
        return "自然码双拼";
    }
    if (identifier == "shoudao")
    {
        return "首道双拼";
    }
    if (identifier == "microsoft")
    {
        return "微软双拼";
    }
    if (identifier == "smart_abc")
    {
        return "智能 ABC 双拼";
    }
    if (identifier == "sogou")
    {
        return "搜狗双拼";
    }
    if (identifier == "jiajia")
    {
        return "加加双拼";
    }
    if (identifier == "ziguang")
    {
        return "紫光双拼";
    }
    if (identifier == "guobiao")
    {
        return "国标双拼";
    }
    return "小鹤双拼";
}

}
