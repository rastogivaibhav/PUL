"""One final observation per invitation slot. Read private input from stdin only."""
import json
import sys
from collections import Counter


def integer(x, low, high):
    if type(x) is not int or not low <= x <= high:
        raise ValueError("invalid bounded integer")
    return x


def report(invited, age, rows, withdrawn):
    integer(invited, 0, 100000)
    integer(age, 0, 365)
    if type(rows) is not list or type(withdrawn) is not list:
        raise ValueError("invalid cohort")
    removed = {integer(i,1,invited) for i in withdrawn}
    seen, active = set(), []
    for r in rows:
        if type(r) is not dict or set(r) != set("slot consent installed seconds repeat_day second feedback payment_day verified_pence".split()):
            raise ValueError("unexpected fields")
        i = integer(r["slot"],1,invited)
        if i in seen or r["consent"] is not True:
            raise ValueError("duplicate or missing consent")
        seen.add(i)
        if type(r["installed"]) is not bool or type(r["second"]) is not bool or r["feedback"] not in (
                "none","install","docs","integration","trust","pricing"):
            raise ValueError("invalid response")
        if r["seconds"] is None:
            if r["second"] or r["repeat_day"] is not None:
                raise ValueError("activation required")
        else:
            integer(r["seconds"],0,min(age+1,7)*86400)
            if not r["installed"]:
                raise ValueError("installation required")
            if r["repeat_day"] is not None:
                integer(r["repeat_day"],7,min(14,age-r["seconds"]//86400))
        if integer(r["verified_pence"],0,100000000):
            integer(r["payment_day"],0,min(age,30))
        elif r["payment_day"] is not None:
            raise ValueError("unverified payment")
        if i not in removed:
            active.append(r)
    if len(active) < 5:
        return {"suppressed":True}
    counts = Counter(r["feedback"] for r in active)
    def total(field):
        return sum(bool(r[field]) for r in active)
    paid = total("verified_pence")
    return dict(invited=invited, consenting=len(active), installed=total("installed"),
                governed=sum(r["seconds"] is not None for r in active),
                within_5m=sum(r["seconds"] is not None and r["seconds"]<=300 for r in active),
                second=total("second"), repeat=total("repeat_day") if age>=21 else None,
                feedback={k:v for k,v in counts.items() if v>=5},
                payments=paid if age>=30 and (paid==0 or paid>=5) else None,
                gbp_pence=sum(r["verified_pence"] for r in active) if age>=30 and (paid==0 or paid>=5) else None)


def unique(pairs):
    if len(dict(pairs)) != len(pairs):
        raise ValueError("duplicate field")
    return dict(pairs)


if __name__ == "__main__":
    try:
        print(json.dumps(report(**json.load(sys.stdin, object_pairs_hook=unique)),sort_keys=True))
    except (ValueError, TypeError, RecursionError):
        sys.exit("Invalid private cohort")
