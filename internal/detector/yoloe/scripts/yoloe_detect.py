import argparse
import json
import os
import sys
import tempfile

os.environ.setdefault("MPLCONFIGDIR", os.path.join(tempfile.gettempdir(), "diagrok-matplotlib"))
os.environ.setdefault("YOLO_CONFIG_DIR", os.path.join(tempfile.gettempdir(), "diagrok-yolo"))
os.environ.setdefault("XDG_CACHE_HOME", os.path.join(tempfile.gettempdir(), "diagrok-cache"))

from ultralytics import YOLO


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--image", required=True)
    parser.add_argument("--model", required=True)
    parser.add_argument("--classes", required=True)
    parser.add_argument("--confidence", type=float, required=True)
    parser.add_argument("--image-width", type=float, required=True)
    parser.add_argument("--image-height", type=float, required=True)
    args = parser.parse_args()

    classes = [value.strip() for value in args.classes.split(",") if value.strip()]
    if not classes:
        raise ValueError("--classes must not be empty")

    model = YOLO(args.model)
    model.set_classes(classes, model.get_text_pe(classes))
    results = model.predict(args.image, conf=args.confidence, imgsz=960, verbose=False)

    nodes = []
    for result in results:
        if result.boxes is None:
            continue
        for box in result.boxes:
            class_index = int(box.cls.item())
            label = result.names[class_index]
            confidence = float(box.conf.item())
            x1, y1, x2, y2 = [float(value) for value in box.xyxy[0].tolist()]
            nodes.append(
                {
                    "id": f"yoloe_{len(nodes) + 1:03d}",
                    "label": "",
                    "semantics": {"kind": label.replace(" ", "_")},
                    "appearance": {
                        "bounds": {
                            "x": x1 / args.image_width,
                            "y": y1 / args.image_height,
                            "w": (x2 - x1) / args.image_width,
                            "h": (y2 - y1) / args.image_height,
                        },
                        "shape": label.replace(" ", "_"),
                        "confidence": confidence,
                    },
                }
            )

    json.dump(nodes, sys.stdout, ensure_ascii=False)


if __name__ == "__main__":
    main()
