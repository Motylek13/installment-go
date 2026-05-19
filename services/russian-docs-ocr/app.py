"""Local HTTP wrapper for RussianDocsOCR — no outbound document uploads."""

from __future__ import annotations

import os
import re
import tempfile
import time
from typing import Any

import cv2
import numpy as np
from fastapi import FastAPI, File, Form, UploadFile
from fastapi.responses import JSONResponse

app = FastAPI(title="RussianDocsOCR Service", version="1.0.0")

_pipeline = None


def get_pipeline():
    global _pipeline
    if _pipeline is None:
        from russian_docs_ocr.document_processing import Pipeline

        model_format = os.getenv("RUSSIAN_DOCS_OCR_FORMAT", "ONNX")
        device = os.getenv("RUSSIAN_DOCS_OCR_DEVICE", "cpu")
        _pipeline = Pipeline(model_format=model_format, device=device, verbose=False)
    return _pipeline


def read_upload(file: UploadFile) -> np.ndarray:
    data = file.file.read()
    arr = np.frombuffer(data, dtype=np.uint8)
    img = cv2.imdecode(arr, cv2.IMREAD_COLOR)
    if img is None:
        raise ValueError(f"cannot decode image: {file.filename}")
    return img


def format_passport_number(value: str) -> str:
    digits = re.sub(r"\D", "", value or "")
    if len(digits) == 10:
        return f"{digits[0:2]} {digits[2:4]} {digits[4:10]}"
    if len(digits) == 9:
        return f"{digits[0:2]} {digits[2:4]} {digits[4:9]}"
    return value.strip()


def map_ocr_fields(ocr: dict[str, Any] | None) -> dict[str, str]:
    if not ocr:
        return {}
    first = (ocr.get("First_name_ru") or "").strip()
    middle = (ocr.get("Middle_name_ru") or "").strip()
    first_name = " ".join(part for part in (first, middle) if part).strip()
    return {
        "first_name": first_name,
        "last_name": (ocr.get("Last_name_ru") or "").strip(),
        "passport": format_passport_number(ocr.get("Licence_number") or ""),
        "passport_issued_by": (ocr.get("Issue_organization_ru") or "").strip(),
        "passport_issue_date": (ocr.get("Issue_date") or "").strip(),
        "registration_address": (ocr.get("Living_region_ru") or "").strip(),
        "birth_date": (ocr.get("Birth_date") or "").strip(),
    }


def merge_extracted(main: dict[str, str], reg: dict[str, str]) -> dict[str, str]:
    out = dict(main)
    for key, value in reg.items():
        if value and not out.get(key):
            out[key] = value
    if reg.get("registration_address"):
        out["registration_address"] = reg["registration_address"]
        if not out.get("address"):
            out["address"] = reg["registration_address"]
    return out


def run_pipeline(img: np.ndarray, *, check_quality: bool, img_size: int) -> dict[str, Any]:
    pipeline = get_pipeline()
    started = time.perf_counter()
    result = pipeline(
        img,
        check_quality=check_quality,
        low_quality=True,
        img_size=img_size,
    )
    duration_ms = int((time.perf_counter() - started) * 1000)
    report = result.full_report
    ocr = report.get("OCR") or {}
    return {
        "doc_type": report.get("DocType"),
        "ocr": ocr,
        "quality": report.get("Quality"),
        "timings": report.get("Timings"),
        "extracted": map_ocr_fields(ocr),
        "duration_ms": duration_ms,
    }


@app.get("/health")
def health():
    return {
        "ok": True,
        "engine": "russiandocsocr",
        "privacy": "local-only",
        "format": os.getenv("RUSSIAN_DOCS_OCR_FORMAT", "ONNX"),
        "device": os.getenv("RUSSIAN_DOCS_OCR_DEVICE", "cpu"),
    }


@app.post("/extract")
async def extract(
    main_page: UploadFile = File(...),
    registration_page: UploadFile | None = File(None),
    check_quality: bool = Form(False),
    img_size: int = Form(1500),
):
    try:
        main_img = read_upload(main_page)
        main_result = run_pipeline(main_img, check_quality=check_quality, img_size=img_size)
        reg_result: dict[str, Any] | None = None
        if registration_page is not None and registration_page.filename:
            reg_img = read_upload(registration_page)
            reg_result = run_pipeline(reg_img, check_quality=check_quality, img_size=img_size)

        extracted = merge_extracted(
            main_result.get("extracted") or {},
            (reg_result or {}).get("extracted") or {},
        )
        return {
            "engine": "russiandocsocr",
            "extracted": extracted,
            "doc_type": main_result.get("doc_type"),
            "doc_type_registration": (reg_result or {}).get("doc_type"),
            "ocr": main_result.get("ocr"),
            "ocr_registration": (reg_result or {}).get("ocr") if reg_result else None,
            "quality": main_result.get("quality"),
            "duration_ms": int(main_result.get("duration_ms", 0))
            + int((reg_result or {}).get("duration_ms") or 0),
        }
    except Exception as exc:  # noqa: BLE001 — return error to Go caller
        return JSONResponse(
            status_code=422,
            content={"error": str(exc), "engine": "russiandocsocr"},
        )


@app.on_event("startup")
def warmup():
  # Load models once at startup so first user request is faster.
    try:
        get_pipeline()
    except Exception as exc:  # noqa: BLE001
        print(f"[!] RussianDocsOCR warmup failed: {exc}")
