FROM python:3.13-slim
WORKDIR /infra
RUN pip install --no-cache-dir boto3==1.42.49 "psycopg[binary]==3.2.13"
COPY provision.py scaler.py ./
