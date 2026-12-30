"""将 WoodMart 章节映射为可编辑的 go_wp 动效属性。只依赖原生节点，不输出额外运行脚本。"""


def movement(node, **effects):
    node["props"].setdefault("advanced", {}).setdefault("interaction", effects)
    return node


def progress(node, frames, start=0, end=30, *, name="approach", part="", step=0, device=""):
    track = {
        "name": name,
        "easing": "ease-out",
        "scroll": {"scrub": True, "start": f"cover {start}%", "end": f"cover {end}%"},
        "frames": [
            {"offset": offset, "opacity": "1", "transform": transform} for offset, transform in frames
        ],
    }
    if part:
        track["target"] = part
    if device:
        track["device"] = device
    if step:
        track["staggerMs"] = step
    if part == "item":
        track["scroll"] = {"once": True}
    return movement(node, animationTracks=[track])


def title(node, box):
    # 外层只裁切标题，内层字面全程不降对比度。
    line = box([progress(node, [(0, "translateY(100%)"), (100, "translateY(0px)")], 0, 10, name="line")])
    line["props"]["box"] = {"overflow": "clip"}
    return line


def image(node, index=0, *, tilt=False):
    return movement(
        node,
        entrance="mask-in",
        entranceDuration="normal",
        entranceEasing="circ-out",
        entranceDelay=round(0.1 * (index % 3), 1),
        scrollReveal="reveal",
        **({"pointerEffect": "tilt"} if tilt else {}),
    )


def drift(node, index=0):
    if index % 2:
        return movement(node, scrollStory="parallax")
    return progress(
        node, [(0, "translateY(36px) scale(0.97)"), (100, "translateY(0px) scale(1)")], 3, 39, name="focus"
    )


def collection(node, featured=False):
    s = node["props"]
    s.setdefault("hoverSecondImage", True)
    s.setdefault("quickView", True)
    # 卡片文字可立即阅读，滚动只改变位置。首页和长目录采用不同错峰，避免长列表尾部等待。
    return progress(
        node,
        [
            (0, "translateY(42px) scale(0.97)"),
            (72, "translateY(4px) scale(1)"),
            (100, "translateY(0px) scale(1)"),
        ],
        0,
        28 if featured else 20,
        name="shelf",
        part="item",
        step=65 if featured else 30,
    )


def button(node, secondary=False):
    return movement(node, hoverEffect="lift" if secondary else "shine", activeEffect="press")
