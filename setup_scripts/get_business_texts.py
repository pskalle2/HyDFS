from pathlib import Path
import re, os
from kaggle.api.kaggle_api_extended import KaggleApi

DATASET = "jensenbaxter/10dataset-text-document-classification"

# ✅ Point to ../kaggle_data relative to this script's location
BASE_DIR = Path(__file__).resolve().parent.parent / "kaggle_data"
TMP_DIR = BASE_DIR / "kaggle_tmp"
OUT_DIR = BASE_DIR / "business_txt"

# Ensure directories exist
TMP_DIR.mkdir(parents=True, exist_ok=True)
OUT_DIR.mkdir(parents=True, exist_ok=True)

api = KaggleApi()
api.authenticate()

# Download the dataset into kaggle_data/kaggle_tmp and unzip it
api.dataset_download_files(DATASET, path=str(TMP_DIR), unzip=True)

# Move only business_1.txt ... business_20.txt into kaggle_data/business_txt
pattern = re.compile(r"^business_(\d+)\.txt$", re.IGNORECASE)
moved = []
for p in TMP_DIR.rglob("*"):
    if p.is_file():
        m = pattern.match(p.name)
        if m:
            idx = int(m.group(1))
            if 1 <= idx <= 20:
                dest = OUT_DIR / p.name
                dest.write_bytes(p.read_bytes())
                moved.append(dest.name)

if moved:
    moved = sorted(moved, key=lambda n: int(re.search(r"(\d+)", n).group(1)))
    print("Downloaded files:")
    for name in moved:
        print(" -", name)
    print(f"\nSaved in: {OUT_DIR.resolve()}")
else:
    print("No matching business_i.txt files found in the dataset.")