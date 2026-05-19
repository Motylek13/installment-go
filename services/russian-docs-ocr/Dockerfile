FROM python:3.11-slim-bookworm

ARG RUSSIAN_DOCS_OCR_REPO=https://github.com/protei300/RussianDocsOCR.git
ARG RUSSIAN_DOCS_OCR_REF=main

ENV PYTHONUNBUFFERED=1 \
    RUSSIAN_DOCS_OCR_FORMAT=ONNX \
    RUSSIAN_DOCS_OCR_DEVICE=cpu

RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    libgl1 \
    libglib2.0-0 \
    libgomp1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt
RUN git clone --depth 1 --branch "${RUSSIAN_DOCS_OCR_REF}" "${RUSSIAN_DOCS_OCR_REPO}" RussianDocsOCR

WORKDIR /opt/RussianDocsOCR
# Install library without pulling GPU-only / cloud deps from upstream requirements.
RUN pip install --no-cache-dir --no-deps -e . \
    && pip install --no-cache-dir \
    numpy==1.26.1 \
    opencv-contrib-python-headless==4.8.1.78 \
    onnxruntime==1.16.3 \
    Pillow==10.1.0 \
    matplotlib==3.8.0 \
    PyYAML==6.0.1 \
    scikit-learn==1.3.2 \
    tqdm==4.66.1 \
    py-cpuinfo==9.0.0 \
    pandas==2.1.2

COPY requirements.txt /app/requirements.txt
RUN pip install --no-cache-dir -r /app/requirements.txt

COPY app.py /app/app.py
WORKDIR /app

EXPOSE 8090
CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8090"]
