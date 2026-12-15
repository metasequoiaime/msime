// Adapted from MSIME-Apple b637828e15eafcb5e459edd270a962dd14517285.
#include "CandidateSkin.h"

#include <algorithm>
#include <cerrno>
#include <cctype>
#include <cmath>
#include <cstdlib>
#include <fcntl.h>
#include <sstream>
#include <sys/stat.h>
#include <system_error>
#include <unordered_map>
#include <utility>
#include <unistd.h>

namespace msime::mac
{
namespace
{
std::filesystem::path ConfiguredSkinsRoot;

constexpr Rgba Rgb(unsigned rgb, float alpha = 1.0f)
{
    return {((rgb >> 16) & 0xFFu) / 255.0f, ((rgb >> 8) & 0xFFu) / 255.0f, (rgb & 0xFFu) / 255.0f, alpha};
}

float LinearChannel(float component)
{
    return component <= 0.04045f ? component / 12.92f : std::pow((component + 0.055f) / 1.055f, 2.4f);
}

float RelativeLuminance(Rgba color)
{
    return (0.2126f * LinearChannel(color.r)) + (0.7152f * LinearChannel(color.g)) + (0.0722f * LinearChannel(color.b));
}

Rgba ContrastingText(Rgba fill, Rgba fallback)
{
    if (fill.a < 0.85f)
    {
        return fallback;
    }
    return RelativeLuminance(fill) < 0.45f ? Rgba{1.0f, 1.0f, 1.0f, 1.0f} : Rgba{0.1f, 0.1f, 0.1f, 1.0f};
}

std::string Trim(std::string text)
{
    while (!text.empty() && std::isspace(static_cast<unsigned char>(text.front())))
    {
        text.erase(text.begin());
    }
    while (!text.empty() && std::isspace(static_cast<unsigned char>(text.back())))
    {
        text.pop_back();
    }
    return text;
}

bool IsContained(const std::filesystem::path &root, const std::filesystem::path &resource)
{
    if (root.empty()) return false;
    std::error_code ec;
    const auto canonicalRoot = std::filesystem::weakly_canonical(root, ec);
    if (ec) return false;
    const auto canonicalResource = std::filesystem::weakly_canonical(resource, ec);
    if (ec) return false;
    const auto relative = canonicalResource.lexically_relative(canonicalRoot);
    return !relative.empty() && !relative.is_absolute() &&
           std::none_of(relative.begin(), relative.end(), [](const auto &part) { return part == ".."; });
}

void ApplyToolbarStylesheet(const std::filesystem::path &skinsRoot, const SkinPackage &package, bool dark,
                            SkinTokens &tokens);
} // namespace

bool IsSafeSkinId(std::string_view id)
{
    if (id.empty() || id.size() > 64 || !std::isalnum(static_cast<unsigned char>(id.front())))
    {
        return false;
    }
    return std::all_of(id.begin(), id.end(), [](unsigned char ch) {
        return std::islower(ch) || std::isdigit(ch) || ch == '.' || ch == '_' || ch == '-';
    });
}

SkinTokens NativeCandidateTokens(bool dark)
{
    // design-tokens-desktop §1.2 的 macOS 一栏：半透明的系统卡片，实心的品牌绿选中底配白字，细线边框和悬停取文字色的透明度。浅色的选中底就是强调色 #2C7A4B；深色换成更深的 #17783F，白字才能到 4.5:1。
    SkinTokens tokens;
    if (dark)
    {
        tokens.surface = Rgb(0x28282A, 0.97f);
        tokens.border = Rgba{1.0f, 1.0f, 1.0f, 0.12f};
        tokens.text = Rgb(0xF5F5F7);
        tokens.number = Rgb(0x98989D);
        tokens.accent = Rgb(0x5FBF84);
        // 深色的选中底不用强调色 #5FBF84：它上面的白字只有约 2.3:1，换成品牌的强调墨绿 #17783F（msime-web 的 `--accent-ink`），白字约 5.5:1，达到 WCAG AA。强调色本身不变，预编辑文字、选中竖条这些画在卡片上的地方仍用它。
        tokens.selected = Rgb(0x17783F);
        tokens.hover = Rgba{1.0f, 1.0f, 1.0f, 0.10f};
    }
    else
    {
        tokens.surface = Rgb(0xFFFFFF, 0.97f);
        tokens.border = Rgba{0.0f, 0.0f, 0.0f, 0.12f};
        tokens.text = Rgb(0x1D1D1F);
        tokens.number = Rgb(0x6E6E73);
        tokens.accent = Rgb(0x2C7A4B);
        tokens.selected = tokens.accent;
        tokens.hover = Rgba{0.0f, 0.0f, 0.0f, 0.06f};
    }
    tokens.selectedHover = tokens.selected;
    tokens.selectedText = Rgb(0xFFFFFF);
    tokens.selectedNumber = Rgb(0xFFFFFF, 0.82f);
    return tokens;
}

void ApplyNativeGlassCandidateContrast(SkinTokens &tokens, bool dark)
{
    tokens.number = Rgb(dark ? 0xD1D1D6 : 0x202024);
    tokens.selectedNumber = Rgb(0xFFFFFF);
    if (dark)
    {
        // 玻璃底板上的深色选中行保留浅绿底配深色字（约 7.2:1，序号约 6.0:1），本来就达到 AA，不跟着非玻璃的 #17783F 换。
        tokens.selected = tokens.selectedHover = Rgb(0x5FBF84);
        tokens.selectedText = Rgb(0x102419);
        tokens.selectedNumber = Rgb(0x1D3327);
    }
}

void DeriveSelectedForegrounds(SkinTokens &tokens, bool text, bool number, bool translation)
{
    if (text)
    {
        tokens.selectedText = ContrastingText(tokens.selected, tokens.text);
    }
    if (number)
    {
        const Rgba contrast = ContrastingText(tokens.selected, tokens.number);
        tokens.selectedNumber = tokens.selected.a < 0.85f ? tokens.number : Rgba{contrast.r, contrast.g, contrast.b, 0.82f};
    }
    if (translation && tokens.translation)
    {
        // 选中释义是选中底色上的次要色，设计稿里就是选中序号的颜色（dc.html L1533 candSelTr），所以取同样的 0.82。更淡的 0.72 在 #4D6BFE 这样的中等亮度底色上对比度只剩 3:1 左右，读音行再减淡就读不清了。
        const Rgba contrast = ContrastingText(tokens.selected, *tokens.translation);
        tokens.selectedTranslation = tokens.selected.a < 0.85f ? *tokens.translation : Rgba{contrast.r, contrast.g, contrast.b, 0.82f};
    }
}

float ForegroundContrast(Rgba foreground, Rgba fill)
{
    const float a = foreground.a;
    const float drawn = RelativeLuminance(Rgba{a * foreground.r + (1.0f - a) * fill.r, a * foreground.g + (1.0f - a) * fill.g,
                                               a * foreground.b + (1.0f - a) * fill.b, 1.0f});
    const float behind = RelativeLuminance(fill);
    return (std::max(drawn, behind) + 0.05f) / (std::min(drawn, behind) + 0.05f);
}

Rgba SelectedRowGloss(const SkinTokens &tokens)
{
    if (tokens.selected.a < 0.85f || ForegroundContrast(tokens.selectedNumber, tokens.selected) >= kSelectedGlossMinContrast)
    {
        return tokens.selectedNumber;
    }
    Rgba gloss = tokens.selectedText;
    for (int step = 82; step <= 100; ++step)
    {
        gloss.a = static_cast<float>(step) / 100.0f;
        if (ForegroundContrast(gloss, tokens.selected) >= kSelectedGlossMinContrast)
        {
            break;
        }
    }
    return gloss;
}

ResolvedSkin StyledCandidateSkin(ResolvedSkin skin, const CandidateWindowStyle &style)
{
    SkinTokens &tokens = skin.tokens;
    if (style.cornerRadius)
        tokens.radius = static_cast<float>(std::clamp(*style.cornerRadius, 0.0, 32.0));
    if (style.padding) tokens.pad = static_cast<float>(std::clamp(*style.padding, 0.0, 16.0));
    const float opacity = static_cast<float>(std::clamp(style.opacity, 0.0, 1.0));
    // 100% 表示卡片底色完全不透明，更低档位才按解析后的底色 alpha 淡化。
    tokens.surface.a = opacity >= 1.0f ? 1.0f : tokens.surface.a * opacity;
    tokens.border.a *= opacity;
    skin.backgroundOpacity *= opacity;
    const double scale = style.scale > 0.0 ? style.scale : 1.0;
    tokens.radius = static_cast<float>(tokens.radius * scale);
    tokens.candidateRadius = static_cast<float>(tokens.candidateRadius * scale);
    tokens.selectedRadius = static_cast<float>(tokens.selectedRadius * scale);
    tokens.pad = static_cast<float>(tokens.pad * scale);
    const auto scaledPadding = [scale](std::optional<double> value) -> std::optional<double> {
        return value ? std::optional<double>(std::clamp(*value, 0.0, 16.0) * scale) : std::nullopt;
    };
    tokens.paddingHorizontal = scaledPadding(style.paddingHorizontal ? style.paddingHorizontal : style.padding);
    tokens.paddingVertical = scaledPadding(style.paddingVertical ? style.paddingVertical : style.padding);
    tokens.itemPaddingHorizontal = scaledPadding(style.itemPaddingHorizontal);
    tokens.itemPaddingVertical = scaledPadding(style.itemPaddingVertical);
    tokens.itemSpacing = scaledPadding(style.itemSpacing);
    tokens.explicitItemRadius = style.itemCornerRadius.has_value();
    // 行圆角在缩放之后推导：边框不随整体大小变粗，缩放后的内边距和它比较才是窗口实际留的距离。用户圆角扣除有效内边距，选中与悬停共享同一内轮廓；只调内边距时保留皮肤的行圆角，内边距小到高亮的角会伸出卡片时才把它调圆。
    if (style.itemCornerRadius)
        tokens.candidateRadius = tokens.selectedRadius = static_cast<float>(std::clamp(*style.itemCornerRadius, 0.0, 32.0) * scale);
    else if (style.cornerRadius)
        tokens.candidateRadius = tokens.selectedRadius = std::max(0.0f, tokens.radius - std::min(CandidateInset(tokens), CandidateVerticalInset(tokens)));
    else if (style.padding || style.paddingHorizontal || style.paddingVertical)
    {
        const float floor = CandidateRowRadiusFloor(tokens);
        tokens.candidateRadius = std::max(tokens.candidateRadius, floor);
        tokens.selectedRadius = std::max(tokens.selectedRadius, floor);
    }
    skin.decorationTopDip *= scale;
    skin.decorationWidthDip *= scale;
    if (skin.decorationCandidate) skin.decorationCandidate = skin.decorationCandidate->scaled(scale);
    skin.minWidthDip *= scale;
    if (skin.canvas) {
        skin.canvas->panelOpacity *= opacity;
        auto insets = [scale](SkinInsets &box) { box.top *= scale; box.right *= scale; box.bottom *= scale; box.left *= scale; };
        if (skin.canvas->content) insets(*skin.canvas->content);
        insets(skin.canvas->outer);
        if (skin.canvas->border) for (auto &width : skin.canvas->border->width) width *= scale;
        if (skin.canvas->lineGap) *skin.canvas->lineGap *= scale;
        for (auto &decoration : skin.canvas->decorations) {
            decoration.width *= scale; decoration.height *= scale;
            decoration.offsetX *= scale; decoration.offsetY *= scale;
        }
        if (style.paddingHorizontal || style.paddingVertical) {
            auto content = CanvasContentInsets(*skin.canvas, CandidateInset(tokens), CandidateVerticalInset(tokens));
            if (style.paddingHorizontal) content.left = content.right = *tokens.paddingHorizontal;
            if (style.paddingVertical) content.top = content.bottom = *tokens.paddingVertical;
            skin.canvas->content = content;
        }
    }
    return skin;
}

std::optional<Rgba> ParseCssColor(std::string_view text)
{
    std::string value = Trim(std::string(text));
    if (value.empty() || value == "auto" || value == "none")
    {
        return std::nullopt;
    }
    if (value == "transparent")
    {
        return Rgba{0.0f, 0.0f, 0.0f, 0.0f};
    }
    if (value.rfind("rgba(", 0) == 0 || value.rfind("rgb(", 0) == 0)
    {
        const auto open = value.find('(');
        const auto close = value.rfind(')');
        if (open == std::string::npos || close == std::string::npos || close <= open || close != value.size() - 1)
        {
            return std::nullopt;
        }
        std::string inner = value.substr(open + 1, close - open - 1);
        for (char &ch : inner)
        {
            if (ch == ',' || ch == '/')
            {
                ch = ' ';
            }
        }
        std::istringstream stream(inner);
        float r = 0;
        float g = 0;
        float b = 0;
        float a = 1.0f;
        if (!(stream >> r >> g >> b))
        {
            return std::nullopt;
        }
        stream >> std::ws;
        if (!stream.eof()) {
            if (!(stream >> a)) return std::nullopt;
            stream >> std::ws;
        }
        if (!stream.eof() || !std::isfinite(r) || !std::isfinite(g) || !std::isfinite(b) || !std::isfinite(a) ||
            r < 0 || r > 255 || g < 0 || g > 255 || b < 0 || b > 255 || a < 0 || a > 1)
            return std::nullopt;
        return Rgba{r / 255.0f, g / 255.0f, b / 255.0f, a};
    }
    if (value.front() == '#')
    {
        value.erase(value.begin());
    }
    if (!std::all_of(value.begin(), value.end(), [](unsigned char ch) { return std::isxdigit(ch); }))
        return std::nullopt;
    auto hexByte = [](const std::string &hex) { return static_cast<int>(std::stoul(hex, nullptr, 16)); };
    try
    {
        if (value.size() == 3)
        {
            return Rgba{hexByte(std::string(2, value[0])) / 255.0f, hexByte(std::string(2, value[1])) / 255.0f,
                        hexByte(std::string(2, value[2])) / 255.0f, 1.0f};
        }
        if (value.size() == 6)
        {
            return Rgb(static_cast<unsigned>(std::stoul(value, nullptr, 16)));
        }
        if (value.size() == 8)
        {
            const unsigned long packed = std::stoul(value, nullptr, 16);
            return Rgb(static_cast<unsigned>((packed >> 8) & 0xFFFFFFu), static_cast<float>(packed & 0xFFu) / 255.0f);
        }
    }
    catch (...)
    {
    }
    return std::nullopt;
}

namespace
{
std::string Lowercase(std::string value)
{
    std::transform(value.begin(), value.end(), value.begin(),
                   [](unsigned char ch) { return static_cast<char>(std::tolower(ch)); });
    return value;
}

std::string StripCssComments(std::string text)
{
    std::size_t cursor = 0;
    while ((cursor = text.find("/*", cursor)) != std::string::npos)
    {
        const std::size_t end = text.find("*/", cursor + 2);
        if (end == std::string::npos)
        {
            text.erase(cursor);
            break;
        }
        text.erase(cursor, end + 2 - cursor);
    }
    return text;
}

std::optional<Rgba> FindCssColor(std::string value)
{
    value = Trim(value);
    if (const auto direct = ParseCssColor(value))
    {
        return direct;
    }
    for (const char *prefix : {"rgba(", "rgb("})
    {
        const std::size_t begin = value.find(prefix);
        if (begin != std::string::npos)
        {
            const std::size_t end = value.find(')', begin + std::char_traits<char>::length(prefix));
            if (end != std::string::npos)
            {
                if (const auto parsed = ParseCssColor(value.substr(begin, end - begin + 1)))
                {
                    return parsed;
                }
            }
        }
    }
    const std::size_t hash = value.find('#');
    if (hash != std::string::npos)
    {
        std::size_t end = hash + 1;
        while (end < value.size() && std::isxdigit(static_cast<unsigned char>(value[end]))) ++end;
        if (const auto parsed = ParseCssColor(value.substr(hash, end - hash)))
        {
            return parsed;
        }
    }
    return std::nullopt;
}

std::optional<float> ParseCssLength(std::string value)
{
    value = Trim(value);
    char *end = nullptr;
    const float number = std::strtof(value.c_str(), &end);
    if (end == value.c_str() || !std::isfinite(number) || number < 0.0f || number > 64.0f)
    {
        return std::nullopt;
    }
    const std::string unit = Lowercase(Trim(end));
    if (!unit.empty() && unit != "px")
    {
        return std::nullopt;
    }
    return number;
}

std::string ResolveCssVariable(std::string value, const std::unordered_map<std::string, std::string> &variables)
{
    for (int pass = 0; pass < 4; ++pass)
    {
        const std::size_t begin = value.find("var(");
        if (begin == std::string::npos) break;
        const std::size_t end = value.find(')', begin + 4);
        if (end == std::string::npos) break;
        std::string key = Trim(value.substr(begin + 4, end - begin - 4));
        const std::size_t fallback = key.find(',');
        std::string replacement;
        if (fallback != std::string::npos)
        {
            replacement = Trim(key.substr(fallback + 1));
            key = Trim(key.substr(0, fallback));
        }
        key = Lowercase(key);
        const auto found = variables.find(key);
        if (found != variables.end()) replacement = found->second;
        if (replacement.empty()) break;
        value.replace(begin, end - begin + 1, replacement);
    }
    return value;
}

void ApplyToolbarCssProperty(std::string property, std::string value, const std::string &selector,
                             const std::unordered_map<std::string, std::string> &variables, SkinTokens &tokens)
{
    property = Lowercase(Trim(property));
    value = ResolveCssVariable(Trim(value), variables);
    const std::string loweredSelector = Lowercase(selector);
    const bool hover = loweredSelector.find(":hover") != std::string::npos || loweredSelector.find("hover") != std::string::npos;
    const bool selected = loweredSelector.find(":active") != std::string::npos ||
                          loweredSelector.find("selected") != std::string::npos ||
                          loweredSelector.find("active") != std::string::npos;
    auto colorTarget = [&](const std::optional<Rgba> &color, const std::string &customProperty) {
        if (!color) return;
        if (customProperty == "accent") tokens.accent = *color;
        else if (customProperty == "selected") tokens.selected = *color;
        else if (customProperty == "hover") tokens.hover = *color;
        else if (customProperty == "surface") tokens.surface = *color;
        else if (customProperty == "border") tokens.border = *color;
        else if (customProperty == "text") tokens.text = *color;
    };
    if (!property.empty() && property.front() == '-')
    {
        static const std::pair<const char *, const char *> names[] = {
            {"--toolbar-accent", "accent"}, {"--ftb-accent", "accent"}, {"--accent-color", "accent"},
            {"--accent-strong", "accent"},   {"--toolbar-selected", "selected"}, {"--ftb-selected", "selected"},
            {"--toolbar-hover", "hover"},    {"--ftb-hover", "hover"}, {"--toolbar-bg", "surface"},
            {"--toolbar-background", "surface"}, {"--toolbar-surface", "surface"}, {"--ftb-bg", "surface"},
            {"--toolbar-border", "border"},  {"--ftb-border", "border"}, {"--toolbar-text", "text"},
            {"--ftb-text", "text"},
        };
        for (const auto &[name, target] : names)
        {
            if (property == name)
            {
                colorTarget(FindCssColor(value), target);
                break;
            }
        }
        if (property == "--toolbar-radius" || property == "--ftb-radius")
        {
            if (const auto length = ParseCssLength(value)) tokens.radius = *length;
        }
        if (property == "--toolbar-border-width" || property == "--ftb-border-width")
        {
            if (const auto length = ParseCssLength(value)) tokens.borderWidth = *length;
        }
        if (property == "--toolbar-padding" || property == "--ftb-padding")
        {
            if (const auto length = ParseCssLength(value)) tokens.pad = *length;
        }
        return;
    }
    if (property == "color")
    {
        colorTarget(FindCssColor(value), "text");
    }
    else if (property == "background" || property == "background-color")
    {
        colorTarget(FindCssColor(value), selected ? "selected" : hover ? "hover" : "surface");
    }
    else if (property == "border-color" || property == "outline-color")
    {
        colorTarget(FindCssColor(value), "border");
    }
    else if (property == "border")
    {
        colorTarget(FindCssColor(value), "border");
        const std::string width = Trim(value.substr(0, value.find_first_of(" \\t")));
        if (const auto length = ParseCssLength(width)) tokens.borderWidth = *length;
    }
    else if (property == "accent-color")
    {
        colorTarget(FindCssColor(value), "accent");
    }
    else if (property == "border-radius")
    {
        if (const auto length = ParseCssLength(value)) tokens.radius = *length;
    }
    else if (property == "border-width")
    {
        if (const auto length = ParseCssLength(value)) tokens.borderWidth = *length;
    }
    else if (property == "padding" || property == "padding-left" || property == "padding-inline")
    {
        if (const auto length = ParseCssLength(value)) tokens.pad = *length;
    }
}

void ApplyToolbarStylesheet(const std::filesystem::path &skinsRoot, const SkinPackage &package, bool dark,
                            SkinTokens &tokens)
{
    constexpr std::size_t kMaxToolbarStylesheetBytes = 65536;
    if (package.toolbarStylesheet.empty()) return;
    const std::filesystem::path stylesheet = skinsRoot / package.id / package.toolbarStylesheet;
    std::error_code ec;
    if (!IsContained(skinsRoot / package.id, stylesheet) || !std::filesystem::is_regular_file(stylesheet, ec) || ec)
        return;
    const int descriptor = ::open(stylesheet.c_str(), O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_NONBLOCK);
    if (descriptor < 0) return;
    struct CloseOnExit {
        int descriptor;
        ~CloseOnExit() { ::close(descriptor); }
    } close_on_exit{descriptor};
    struct stat metadata {};
    if (::fstat(descriptor, &metadata) != 0 || !S_ISREG(metadata.st_mode)) return;
    std::string stylesheetBytes(kMaxToolbarStylesheetBytes + 1, '\0');
    std::size_t length = 0;
    while (length < stylesheetBytes.size()) {
        const ssize_t count = ::read(descriptor, stylesheetBytes.data() + length,
                                     stylesheetBytes.size() - length);
        if (count > 0) {
            length += static_cast<std::size_t>(count);
            continue;
        }
        if (count < 0 && errno == EINTR) continue;
        if (count < 0) return;
        break;
    }
    if (length > kMaxToolbarStylesheetBytes) return;
    stylesheetBytes.resize(length);
    const std::string css = StripCssComments(std::move(stylesheetBytes));
    std::unordered_map<std::string, std::string> variables;
    std::size_t cursor = 0;
    while (cursor < css.size())
    {
        const std::size_t open = css.find('{', cursor);
        if (open == std::string::npos) break;
        const std::size_t close = css.find('}', open + 1);
        if (close == std::string::npos) break;
        const std::string selector = Trim(css.substr(cursor, open - cursor));
        cursor = close + 1;
        if (selector.empty() || selector.front() == '@') continue;
        const std::string lowered = Lowercase(selector);
        if ((lowered.find("dark") != std::string::npos && !dark) ||
            (lowered.find("light") != std::string::npos && dark))
            continue;
        const std::string blockText = css.substr(open + 1, close - open - 1);
        std::vector<std::pair<std::string, std::string>> declarations;
        declarations.reserve(
            static_cast<std::size_t>(std::count(blockText.begin(), blockText.end(), ';')) + 1);
        std::stringstream block(blockText);
        std::string declaration;
        while (std::getline(block, declaration, ';'))
        {
            const std::size_t colon = declaration.find(':');
            if (colon == std::string::npos) continue;
            std::string property = Trim(declaration.substr(0, colon));
            std::string value = Trim(declaration.substr(colon + 1));
            if (property.empty() || value.empty()) continue;
            if (value.size() >= 10 && Lowercase(value.substr(value.size() - 10)) == "!important")
                value = Trim(value.substr(0, value.size() - 10));
            declarations.emplace_back(std::move(property), std::move(value));
        }
        for (const auto &[property, value] : declarations)
            if (!property.empty() && property.front() == '-') variables[Lowercase(Trim(property))] = value;
        for (const auto &[property, value] : declarations)
            ApplyToolbarCssProperty(property, value, selector, variables, tokens);
    }
    tokens.selectedText = ContrastingText(tokens.selected, tokens.text);
}
} // namespace

SkinTokens ToolbarSkinTokens(const ResolvedSkin &skin, const std::filesystem::path &skinsRoot)
{
    // The toolbar and the menus derive from the candidate palette (THEME_CONTRACT §3). A drawn package may still restyle its toolbar through its manifest `[toolbar]` table and the primitive stylesheet properties understood above; CSS layout, scripts, images and effects never enter the AppKit view.
    SkinTokens tokens = skin.tokens;
    // A package's card radius is in skin.tokens.radius; the toolbar starts from the native radius instead and takes only the package's toolbar radius.
    tokens.radius = NativeCandidateTokens(skin.dark).radius;
    tokens.translation.reset();
    tokens.selectedTranslation.reset();
    tokens.divider.reset();
    if (!skin.candidateSkin.empty())
    {
        std::string error;
        if (const auto package = LoadSkinPackage(skinsRoot, skin.candidateSkin, &error))
        {
            // The manifest's `[toolbar]` first, so the stylesheet below still wins over it.
            const SkinToolbarColors &colors = skin.dark ? package->toolbar.dark : package->toolbar.light;
            const auto apply = [](const std::string &value, Rgba &slot) {
                if (const auto color = ParseCssColor(value)) slot = *color;
            };
            apply(colors.background, tokens.surface);
            apply(colors.border, tokens.border);
            apply(colors.icon, tokens.text);
            apply(colors.hover, tokens.hover);
            if (const auto divider = ParseCssColor(colors.divider)) tokens.divider = *divider;
            // colors.handle has no target: the macOS toolbar's drag handle is the logo, which keeps the brand mark's colours.
            if (package->toolbar.cornerRadiusDip) tokens.radius = static_cast<float>(*package->toolbar.cornerRadiusDip);
            ApplyToolbarStylesheet(skinsRoot, *package, skin.dark, tokens);
        }
    }
    return tokens;
}

// `LoadSkinPackage` 和 `ScanSkinCatalog` 在 SkinManifestBridge.mm 中：清单经宿主 C ABI 交给共享的 client-services 加载器校验。

SkinSlot SkinSlotOfBase(std::string_view base)
{
    for (const ThemeCatalogEntry &entry : ThemeCatalog())
    {
        if (entry.id != base) continue;
        if (entry.appearance == "light") return SkinSlot::light;
        if (entry.appearance == "dark") return SkinSlot::dark;
        break;
    }
    return SkinSlot::both;
}

CustomTheme ApplyCandidateSkin(CustomTheme custom, const std::string &id, const std::string &base,
                               const std::function<SkinSlot(const std::string &)> &slotOf)
{
    const SkinSlot slot = SkinSlotOfBase(base);
    const std::string previous = custom.candidateSkin;
    const bool darkSlotWasEmpty = custom.candidateSkinDark.empty();
    custom.base = base;
    if (slot != SkinSlot::light) custom.candidateSkinDark = id;
    // 旧文档放在浅色槽位里的深色皮肤被新的深色皮肤取代：浅色模式本来就不画它，留着只会让它看起来还在用。
    if (slot == SkinSlot::dark && !previous.empty() && slotOf(previous) == SkinSlot::dark) custom.candidateSkin.clear();
    if (slot != SkinSlot::dark)
    {
        // 只设过一款深色皮肤的旧文档把它存在浅色槽位里，深色模式靠回退取到它；直接覆盖会让它悄悄消失，所以先挪进深色槽位。只挪确知能画在深色模式的（深色底或 system 底）：不知道属于哪个槽位的（包已不在目录里）直接覆盖，不把一个画不出来的 id 留进深色槽位。
        if (slot == SkinSlot::light && darkSlotWasEmpty && !previous.empty())
        {
            const SkinSlot previousSlot = slotOf(previous);
            if (previousSlot == SkinSlot::dark || previousSlot == SkinSlot::both) custom.candidateSkinDark = previous;
        }
        custom.candidateSkin = id;
    }
    return custom;
}

CustomTheme RemoveCandidateSkin(CustomTheme custom, const std::string &id)
{
    if (id.empty() || (custom.candidateSkin != id && custom.candidateSkinDark != id)) return custom;
    if (custom.candidateSkin == id) custom.candidateSkin.clear();
    if (custom.candidateSkinDark == id) custom.candidateSkinDark.clear();
    // 取下的是最后一款皮肤：底是应用皮肤时写进来的包 base，两个槽位都空以后 resolve 在两种明暗下都用它，留着深色皮肤的 night 会让浅色模式变成深色，所以改回 system。
    if (custom.candidateSkin.empty() && custom.candidateSkinDark.empty()) custom.base = "system";
    return custom;
}

std::optional<bool> FixedThemeMode(const ResolvedSkin &light, const ResolvedSkin &dark)
{
    if (light.fixedDark && dark.fixedDark && *light.fixedDark == *dark.fixedDark) return light.fixedDark;
    return std::nullopt;
}

bool SupportsSkin(const SkinPackage &package, std::string_view layout, std::string_view theme)
{
    const auto contains = [](const std::vector<std::string> &values, std::string_view value) {
        return std::find(values.begin(), values.end(), value) != values.end();
    };
    return contains(package.layouts, layout) && contains(package.themes, theme);
}

// Only external packages: the built-in looks are global themes now, listed by ThemeCatalog().
std::vector<SkinListEntry> ListSkins(const std::filesystem::path &skinsRoot)
{
    std::vector<SkinListEntry> entries;
    const SkinCatalog catalog = ScanSkinCatalog(skinsRoot);
    entries.reserve(catalog.packages.size());
    for (const SkinPackage &package : catalog.packages)
    {
        entries.push_back({package.id, package.name, false});
    }
    return entries;
}

// `ThemeCatalog` 和 `ResolveSkin` 也在 SkinManifestBridge.mm 中：两者都经宿主 C ABI 由共享的 client-services 主题模块应答。

std::filesystem::path DefaultSkinsRoot()
{
    if (!ConfiguredSkinsRoot.empty())
    {
        return ConfiguredSkinsRoot;
    }
    const char *home = std::getenv("HOME");
    if (home == nullptr || home[0] == '\0')
    {
        return {};
    }
    // 与 RuntimeOptions.h 的 MSIMEDefaultClientStateDirectory 是同一个目录。这里是 full 的目录名；其他版本的输入法启动时经 SetDefaultSkinsRoot 换成自己的状态目录（input_method_main.mm 的 MSIMEConfigureMovableState）。
    return std::filesystem::path(home) / "Library" / "Application Support" / "app.msime.macos" / "skins";
}

void SetDefaultSkinsRoot(std::filesystem::path root)
{
    ConfiguredSkinsRoot = std::move(root);
}
} // namespace msime::mac
