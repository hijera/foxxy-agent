from pathlib import Path
import runpy

TRUSTED_CHECKOUT = Path(r"/absolute/path/to/foxxy-agent")


def main() -> None:
    root = TRUSTED_CHECKOUT.resolve()
    try:
        Path.cwd().resolve().relative_to(root)
    except ValueError:
        return
    adapter = root / ".kimi-code" / "hooks" / "attach_rules.py"
    if not adapter.is_file():
        return
    try:
        adapter.resolve().relative_to(root)
    except ValueError:
        return
    runpy.run_path(str(adapter), run_name="__main__")


if __name__ == "__main__":
    main()
