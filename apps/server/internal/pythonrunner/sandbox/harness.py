# Runs one workflow script. Standard input carries the job, file descriptor 3
# takes the answer, and everything the script prints becomes its log.
import json
import os
import resource
import sys
import traceback

SCRIPT = "script.py"


def script_line(error):
    """The last line of the user's own script that the error passed through."""
    frames = traceback.extract_tb(error.__traceback__)
    return next((frame.lineno for frame in reversed(frames) if frame.filename == SCRIPT), None)


def describe(error):
    text = f"{type(error).__name__}: {error}" if str(error) else type(error).__name__
    line = script_line(error)
    return f"{text} (line {line})" if line else text


def answer(job):
    scope = {"__name__": "script"}
    exec(compile(job["code"], SCRIPT, "exec"), scope)
    if not callable(scope.get("run")):
        return {"error": "Define a function named run(input) that returns the result."}
    return {"result": scope["run"](job["input"])}


def main():
    job = json.load(sys.stdin)
    for name, value in job["limits"].items():
        resource.setrlimit(getattr(resource, name), (value, value))
    os.set_inheritable(3, False)
    sys.path.extend(job["paths"])
    sys.argv = [SCRIPT]
    try:
        reply = json.dumps(answer(job), ensure_ascii=False, allow_nan=False)
    except BaseException as error:
        traceback.print_exc()
        reply = json.dumps({"error": describe(error)[:2000]})
    with open(3, "w", encoding="utf-8", errors="replace") as output:
        output.write(reply)


main()
