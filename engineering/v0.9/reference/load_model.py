"""Offline deterministic simulated-agent schedule, no network or host changes."""
import argparse,json

def simulate(endpoints,metrics=100,interval=60,logs_mb=10,seconds=60,burst=1):
    if not 1<=endpoints<=100000 or not 1<=metrics<=500 or not 1<=interval<=3600 or not 1<=seconds<=3600 or not 1<=burst<=3 or not 0<=logs_mb<=1000:raise ValueError('outside model bounds')
    # Spread endpoints across interval by stable offset; burst models extra batches.
    schedule=[0]*interval
    for device in range(endpoints):schedule[device%interval]+=1
    batches=[schedule[t%interval]*burst for t in range(seconds)]
    return {'endpoints':endpoints,'seconds':seconds,'batches':sum(batches),'peak_batches_per_second':max(batches),'metric_samples':sum(batches)*metrics,'peak_samples_per_second':max(batches)*metrics,'daily_raw_log_gb':endpoints*logs_mb/1000,'network_requests_sent':0,'capacity_verified':False}
if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('--endpoints',type=int,default=1000);p.add_argument('--burst',type=int,default=1);p.add_argument('--seconds',type=int,default=60);a=p.parse_args();print(json.dumps(simulate(a.endpoints,burst=a.burst,seconds=a.seconds),indent=2))
