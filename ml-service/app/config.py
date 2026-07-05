from pydantic_settings import BaseSettings, SettingsConfigDict

class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", extra="ignore")

    ml_host: str = "0.0.0.0"
    ml_port: int = 8000
    model_store: str = "local"
    model_dir: str = "./models"
    s3_bucket: str = ""
    s3_prefix: str = "models/"
    aws_region: str = "eu-central-1"
    log_level: str = "INFO"
    default_horizon_days: int = 30

settings = Settings()