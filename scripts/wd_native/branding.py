"""自有标志资产。只把内置矢量路径和文本交给浏览器排印，不渲染来源文件。"""

import html
import re

from sources import read, save

SYMBOLS = {
    "key": '<path d="M9 25 50 5l41 20-41 20ZM6 35l39 19v40L3 73ZM94 35 55 54v40l42-21Z"/><path fill="white" d="m37 24 13-6 13 6-13 6Z"/>',
    "drop": '<path d="M50 3C44 33 16 43 16 64a34 34 0 1 0 68 0C84 43 58 33 50 3M29 64q0-10 10-18-7 21 11 39-21-2-21-21" fill-rule="evenodd"/>',
    "paw": '<ellipse cx="37" cy="21" rx="10" ry="15"/><ellipse cx="64" cy="21" rx="10" ry="15"/><ellipse cx="14" cy="42" rx="10" ry="14" transform="rotate(-23 14 42)"/><ellipse cx="86" cy="42" rx="10" ry="14" transform="rotate(23 86 42)"/><path d="M50 41C35 41 13 68 17 82S37 90 50 88 80 99 84 82 65 41 50 41"/>',
    "leaf": '<path d="M44 83Q0 86 3 17Q64 35 44 83M51 61Q39 12 96 4Q91 52 51 61M49 97Q49 59 95 54Q85 99 49 97"/>',
    "chair": '<path d="M20 43V17Q20 7 30 7H70Q80 7 80 17V43ZM5 50H95V68H84V94H74L69 68H31L26 94H16V68H5Z"/>',
    "gem": '<path d="M4 36 25 7H44L30 36ZM38 36 50 9 62 36ZM56 7H75L96 36H70ZM5 43H30L45 92ZM38 43H62L50 92ZM70 43H95L55 92Z"/>',
    "frame": '<path d="M5 5H47L24 28V72L47 95H5ZM54 5H96V95H54L76 72V28Z"/><circle cx="50" cy="50" r="15"/>',
    "wave": '<path d="M2 30Q26 6 50 24T98 21V37Q74 61 50 43T2 49ZM2 62Q26 38 50 56T98 53V69Q74 93 50 75T2 81Z"/>',
    "sun": "".join(
        f'<rect x="44" y="1" width="12" height="30" rx="6" transform="rotate({i * 30} 50 50)"/>'
        for i in range(12)
    )
    + '<circle cx="50" cy="50" r="13"/>',
    "peak": '<path d="M1 83 39 12 48 30 21 83ZM29 83 63 18 99 83H78L63 55 49 83Z"/>',
    "page": '<path d="M4 13Q30 9 46 26V92Q31 79 4 80ZM54 26Q70 9 96 13V80Q69 79 54 92Z"/>',
    "ring": '<path fill-rule="evenodd" d="M50 2A48 48 0 1 1 49.99 2M50 19A31 31 0 1 0 50.01 19"/><circle cx="50" cy="50" r="20"/>',
    "bloom": "".join(
        f'<ellipse cx="50" cy="25" rx="11" ry="23" transform="rotate({i * 60} 50 50)"/>' for i in range(6)
    ),
    "plus": '<path d="M34 4H66V34H96V66H66V96H34V66H4V34H34Z"/>',
    "bolt": '<path d="M51 3H85L59 39H92L27 99L40 58H9Z"/>',
    "cup": '<path fill-rule="evenodd" d="M5 24H81V31Q98 30 98 47T74 66Q65 82 45 82T14 64Q5 54 5 24M80 41 78 56Q89 54 89 46T80 41"/><path d="M8 88H83V95H8Z"/>',
}
BRANDS = {
    "books-2": ("墨页", "INKLEAF", "page"),
    "plants": ("植间", "ZHIJIAN", "leaf"),
    "pottery": ("陶序", "TAOXU", "cup"),
    "keyboards": ("键序", "KEYFORM", "key"),
    "perfumes": ("闻时", "SILLAGE", "drop"),
    "pets": ("伴爪", "PAWLY", "paw"),
    "vegetables": ("青畦", "GREENBED", "leaf"),
    "furniture2": ("栖造", "NESTFORM", "chair"),
    "main": ("众集", "MOSAIC", "frame"),
    "jewellery-2": ("砾光", "LUMINA", "gem"),
    "edc": ("轻备", "PACKIT", "key"),
    "electronics-3": ("极流", "VOLTIO", "bolt"),
    "fashion-2": ("流裁", "DRAPE", "wave"),
    "merchandise": ("造趣", "MADEUP", "sun"),
    "christmas-2": ("冬礼", "NORTH", "bloom"),
    "vinyls": ("黑胶", "GROOVE", "ring"),
    "handmade-bags": ("手迹", "ATELIER", "frame"),
    "hemp-shoes": ("麻履", "LINSTEP", "leaf"),
    "t-shirts": ("白衫", "COTTON", "wave"),
    "barbershop": ("理寸", "CUTLINE", "frame"),
    "marketplace2": ("汇巷", "ARCADE", "key"),
    "makeup": ("粉调", "BLUSH", "bloom"),
    "pills": ("益衡", "VITAL", "plus"),
    "organic-farm": ("禾谷", "FIELD", "leaf"),
    "kids": ("小芽", "SPROUT", "sun"),
    "games-light": ("光游", "GLINT", "bolt"),
    "games-dark": ("夜游", "NOXEL", "frame"),
    "food-delivery": ("即味", "QUICKBIT", "cup"),
    "event-agency": ("相遇", "VENUE", "sun"),
    "developer": ("栈桥", "STACK", "key"),
    "architecture-studio": ("筑间", "FORMA", "peak"),
    "mega-electronics": ("矩电", "MATRIX", "key"),
    "megamarket": ("广集", "GRAND", "frame"),
    "accessories": ("物件", "OBJECT", "gem"),
    "smart-home": ("宅联", "NESTIQ", "ring"),
    "school": ("启页", "ORIGIN", "page"),
    "real-estate": ("安寓", "HABITAT", "peak"),
    "beauty": ("素颜", "AURA", "drop"),
    "sweets-bakery": ("酥语", "CRUMB", "bloom"),
    "decor": ("陈设", "STILL", "frame"),
    "retail": ("好物", "HARVEST", "sun"),
    "books": ("纸舟", "FOLIO", "page"),
    "shoes": ("步迹", "STRIDE", "wave"),
    "marketplace": ("万选", "PLAZA", "frame"),
    "electronics": ("频谱", "HERTZ", "wave"),
    "fashion-color": ("色场", "CHROMA", "bloom"),
    "fashion-minimalism": ("素裁", "LINEA", "frame"),
    "tools": ("工匠", "FORGE", "bolt"),
    "grocery": ("邻集", "CORNER", "leaf"),
    "lingerie": ("轻纱", "SILKEN", "bloom"),
    "glasses": ("明眸", "LENS", "ring"),
    "black-friday": ("闪购", "FLASH", "bolt"),
    "retail-2": ("集选", "CURATE", "frame"),
    "handmade": ("作坊", "CRAFT", "sun"),
    "repair": ("修造", "MENDER", "plus"),
    "lawyer": ("律衡", "EQUITY", "page"),
    "corporate-2": ("合域", "UNITED", "frame"),
    "drinks": ("沁饮", "SPLASH", "drop"),
    "medical-marijuana": ("草研", "HERBAL", "leaf"),
    "electronics-2": ("芯联", "PULSE", "key"),
    "fashion": ("经纬", "WEAVE", "wave"),
    "medical": ("和康", "MEDORA", "plus"),
    "coffee": ("焙日", "ROAST", "cup"),
    "camping": ("野营", "OUTPOST", "peak"),
    "alternative-energy": ("旭能", "SOLARA", "sun"),
    "flowers": ("拾花", "PETAL", "bloom"),
    "fashion-flat": ("衣叙", "LOOM", "frame"),
    "bikes": ("骑迹", "SPOKE", "ring"),
    "wine": ("醇境", "VINTAGE", "drop"),
    "landing-gadget": ("微器", "GIZMO", "bolt"),
    "travel": ("行远", "ROAM", "peak"),
    "corporate": ("远见", "VISION", "frame"),
    "magazine": ("刊间", "ISSUE", "page"),
    "hardware": ("硬核", "RIVET", "key"),
    "food": ("食刻", "SAVOUR", "cup"),
    "cosmetics": ("凝露", "DEWY", "drop"),
    "motorcycle": ("引擎", "MOTOR", "bolt"),
    "sport": ("跃动", "MOTION", "wave"),
    "minimalism": ("净物", "PLAIN", "frame"),
    "organic": ("原生", "ORIGO", "leaf"),
    "watches": ("刻度", "TEMPO", "ring"),
    "digitals": ("数域", "PIXEL", "key"),
    "jewellery": ("璞石", "FACET", "gem"),
    "toys": ("玩伴", "PLAYFUL", "sun"),
    "mobile-app": ("掌上", "TAPLY", "frame"),
    "christmas": ("雪季", "NOEL", "bloom"),
    "dark": ("墨夜", "ONYX", "gem"),
    "cars": ("驰途", "DRIVE", "ring"),
    "furniture": ("木里", "TIMBER", "chair"),
    "base-rtl": ("东集", "SOUQ", "sun"),
    "basic": ("本真", "ESSENCE", "frame"),
    "boxed": ("方寸", "CUBIC", "key"),
    "categories": ("分集", "SERIES", "page"),
    "landing": ("初见", "HELLO", "sun"),
    "lookbook": ("型录", "EDIT", "page"),
    "video": ("画格", "FRAME", "ring"),
    "parallax": ("叠景", "DEPTH", "peak"),
    "infinite-scrolling": ("漫游", "WANDER", "wave"),
    "grid": ("格物", "MODUL", "key"),
    "digital-portfolio": ("作品", "FOLIA", "frame"),
}


def color_of(src):
    raw = src["options"].get("primary-color", {})
    value = str(raw.get("idle", "") if isinstance(raw, dict) else raw)
    rgb = re.match(r"rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)", value)
    if rgb:
        channels = [int(s) for s in rgb.groups()]
    elif re.fullmatch("#[0-9a-fA-F]{6}", value):
        channels = list(bytes.fromhex(value[1:]))
    else:
        channels = [36, 67, 77]
    # 白底按钮和标志兼用，保留色相同时压低过亮的主色。
    while (
        sum(w * ((v / 255 + 0.055) / 1.055) ** 2.4 for v, w in zip(channels, [0.2126, 0.7152, 0.0722])) > 0.18
    ):
        channels = [round(v * 0.94) for v in channels]
    return "#" + bytes(channels).hex()


def brand_for(slug, brands=None):
    if brands is not None and not isinstance(brands, dict):
        raise ValueError("brands 必须是按来源标识索引的对象")
    if slug not in (brands or {}):
        if slug not in BRANDS:
            raise ValueError(f"缺少品牌配置 brands.{slug}，需提供 name/latin/symbol")
        return BRANDS[slug]
    entry = brands[slug]
    if not isinstance(entry, dict) or not all(
        isinstance(entry.get(k), str) for k in ("name", "latin", "symbol")
    ):
        raise ValueError(f"brands.{slug} 需提供 name/latin/symbol")
    if (
        not re.fullmatch(r"[一-鿿]{2}", entry["name"])
        or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 .&'-]{0,18}", entry["latin"])
        or entry["symbol"] not in SYMBOLS
    ):
        raise ValueError(f"brands.{slug} 需两个汉字、英文短名和内置标志键")
    return entry["name"], entry["latin"], entry["symbol"]


def render(work, page, brands=None):
    src = read(work / "raw.json")
    name, latin, symbol = brand_for(src["slug"], brands)
    color = color_of(src)
    mark = f'<svg xmlns="http://www.w3.org/2000/svg" width="200" height="200" viewBox="0 0 100 100" fill="{color}">{SYMBOLS[symbol]}</svg>'
    family = "Serif" if symbol in ("cup", "drop", "page", "gem", "chair", "bloom", "leaf") else "Sans"
    logo = (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1080 220" width="1080" height="220">'
        + mark.replace('width="200"', 'x="8" y="10" width="200"')
        + f'<g fill="#191e23" font-family="Noto {family} CJK SC,sans-serif" font-weight="700">'
        + f'<text x="238" y="162" font-size="148">{html.escape(name)}</text>'
        + f'<text x="576" y="150" font-size="100" textLength="478" lengthAdjust="spacingAndGlyphs">{html.escape(latin)}</text></g></svg>'
    )
    out = work / "branding"
    out.mkdir(exist_ok=True)
    light = logo.replace('fill="#191e23"', 'fill="#ffffff"').replace('fill="' + color + '"', 'fill="#ffffff"')
    for key, artwork in [("logo", logo), ("mark", mark), ("logo-light", light)]:
        (out / (key + ".svg")).write_text(artwork, encoding="utf8")
        page.set_content("<style>body{margin:0}svg{display:block}</style>" + artwork)
        page.evaluate("document.fonts.ready")
        page.locator("body>svg").screenshot(path=str(out / (key + ".png")), omit_background=True)
    src["brand"] = {
        "name": name,
        "latin": latin,
        "color": color,
        "logo": str(out / "logo.png"),
        "mark": str(out / "mark.png"),
        "logo-light": str(out / "logo-light.png"),
    }
    save(work / "source.json", src)
