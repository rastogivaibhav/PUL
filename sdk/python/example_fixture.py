import json
import os
import sys
from pul_client import Client, result_from
c=Client(os.environ["F16_TEST_URL"],"a",os.environ["F16_TEST_TOKEN"])
action=sys.argv[1]
if action=="pending":
    r=c.execute("repo.github.create_issue","github:work",{"owner":"Example","repo":"Checkout","title":"fixture"},"f16-shared")
elif action=="recorded":
    r=c.replay_recorded("repo.github.search_code","github:work",{"query":"fixture"}, "f17-python")
    assert r.status=="simulated" and not r.confirmed and r.output["source"]=="recorded"
elif action=="status":
    r=c.execution(sys.argv[2])
elif action=="uncertain":
    r=c.execute("repo.github.create_issue","github:work",{"title":"fixture"},"f16-uncertain")
    assert r.status=="uncertain" and not r.confirmed
elif action=="unknown":
    r=c.execution("rec_1")
    assert r.status=="unknown" and r.raw_status=="future_state" and not r.confirmed
else:
    raise ValueError("invalid fixture action")
print(json.dumps({"status":r.status,"receiptId":r.receipt_id,"approvalId":r.approval_id,"providerEffect":r.provider_effect,"mode":r.mode,"rawStatus":r.raw_status}))
