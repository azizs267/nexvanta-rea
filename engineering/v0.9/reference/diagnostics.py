"""Offline reference algorithms. Inputs must already be authorized, scoped and normalized.
Not an endpoint collector, production RCA engine, or AI model.
"""
import math
from datetime import datetime, timedelta, timezone

def restart_classify(events):
    # Inputs are correlated to ONE boot transition by a trusted normalizer.
    # Match providers as well as IDs; 41/6008 are symptoms, not causes.
    matches={('Microsoft-Windows-Kernel-Power',41):'unclean',('EventLog',6008):'unclean',('User32',1074):'planned',('Microsoft-Windows-WER-SystemErrorReporting',1001):'bugcheck'}
    signals={}; seen=set()
    for e in events:
        tag=matches.get((e['provider'],e['event_id']))
        if tag and e['id'] not in seen:
            seen.add(e['id']); signals.setdefault(tag,[]).append(e['id'])
    if 'planned' in signals and ('unclean' in signals or 'bugcheck' in signals): classification='conflicting'
    elif 'bugcheck' in signals: classification='bugcheck_associated'
    elif 'unclean' in signals: classification='unexpected'
    elif 'planned' in signals: classification='initiated'
    else: classification='unknown'
    return {'classification':classification,'root_cause':'unknown','evidence_ids':sorted(seen),'next_check':'Review boot correlation, crash metadata, changes and available power/thermal evidence.'}

def recurrent_restarts(boots, as_of):
    # Unique boot IDs; only eligible, observed unplanned transitions count.
    # UTC datetime inputs; conflicting repeats are rejected rather than guessed.
    unique={}
    for b in boots:
        key=b['boot_id']; val=(b['at'],b['classification'],b['maintenance'])
        if key in unique and unique[key]!=val: raise ValueError('conflicting boot evidence')
        unique[key]=val
    affected=sorted(k for k,(at,c,m) in unique.items() if as_of-timedelta(hours=24)<at<=as_of and not m and c in ('unexpected','bugcheck_associated'))
    return {'triggered':len(affected)>=2,'boot_ids':affected,'count':len(affected),'root_cause':'unknown'}

def capacity_forecast(points, as_of_day, threshold=95, horizon=14):
    # Daily, equally spaced, observed percent samples; no imputation.
    # OLS baseline: scenario estimate only; no calibrated confidence interval.
    if len(points)<7 or not math.isfinite(as_of_day) or not 0<threshold<=100 or not 0<horizon<=90: return {'state':'unknown'}
    if any(not math.isfinite(t) or not math.isfinite(y) or not 0<=y<=100 for t,y in points):return {'state':'unknown'}
    if points[-1][0]!=as_of_day or any(b[0]-a[0]!=1 for a,b in zip(points,points[1:])):return {'state':'unknown'}
    if points[-1][1]>=threshold:return {'state':'threshold_reached'}
    n=len(points); mx=sum(t for t,y in points)/n; my=sum(y for t,y in points)/n
    slope=sum((t-mx)*(y-my) for t,y in points)/sum((t-mx)**2 for t,y in points)
    fit=lambda t: my+slope*(t-mx)
    rmse=math.sqrt(sum((y-fit(t))**2 for t,y in points)/n)
    # Conservative pilot filter; thresholds provisional, not validated.
    if rmse>3:return {'state':'unknown','reason':'unstable trend'}
    if slope<=0:return {'state':'no_rising_trend'}
    days=(threshold-fit(as_of_day))/slope
    if days<=0:return {'state':'unknown','reason':'fit inconsistent with latest observation'}
    if days>horizon:return {'state':'outside_horizon'}
    return {'state':'candidate_warning','days_to_threshold':round(days,2),'slope_pct_per_day':round(slope,3),'fit_rmse_pct':round(rmse,3),'calibrated_uncertainty':False,'valid_until_day':as_of_day+1}

def cohort_signal(exposed, controls, comparable):
    # Counts of distinct eligible endpoints with failures in the same observation window.
    for total,failed in (exposed,controls):
        if type(total) is not int or type(failed) is not int or not 0<=failed<=total:raise ValueError('invalid counts')
    if not comparable or min(exposed[0],controls[0])<20:return {'state':'unknown'}
    a=exposed[1]/exposed[0];b=controls[1]/controls[0]
    flag=exposed[1]>=3 and a-b>=0.05 and (b==0 or a>=2*b)
    return {'state':'candidate_association' if flag else 'no_candidate_signal','exposed_rate':a,'control_rate':b,'risk_difference':a-b,'causal_claim':False}

def report_fallback(classification, authorized_evidence_ids, model_available=False):
    # No model invocation. Only deterministic content; refuse dangling evidence references.
    ids=classification['evidence_ids']
    if not set(ids)<=set(authorized_evidence_ids):raise ValueError('evidence out of scope')
    return {'classification':classification['classification'],'root_cause':'unknown','evidence_ids':ids,'model_used':False,'next_check':classification['next_check']}
