"""Logging helpers that never include captured headers or body content."""

import logging


def get_logger(name: str) -> logging.Logger:
    return logging.getLogger(f"netscope.{name}")
