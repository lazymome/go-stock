"""Opt-in collection from a candidate public quote endpoint; no trading access."""
from argparse import ArgumentParser
from datetime import datetime, timezone, timedelta
from http.client import HTTPException
import json
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

from flow_board import FlowStore, ROOT, config, import_minutes, import_shares, iso_day, number

PROVIDER = 'eastmoney'
ENDPOINT = 'https://push2his.eastmoney.com/api/qt/stock/kline/get'
SOURCE = '东方财富公开 K 线候选源（不复权；价格/成交额：元；成交量：手）'


def request_json(url, opener=None):
    opener = opener or urlopen
    for attempt in range(2):
        try:
            req = Request(url, headers={'User-Agent': 'Mozilla/5.0', 'Accept': 'application/json',
                                        'Referer': 'https://quote.eastmoney.com/'})
            with opener(req, timeout=10) as response:
                body = response.read(1_000_001)
            if len(body) > 1_000_000:
                raise ValueError('响应过大')
            return json.loads(body)
        except HTTPError as exc:
            exc.close()
            if attempt or exc.code not in (408, 500, 502, 503, 504):
                raise
        except (OSError, HTTPException, URLError):
            if attempt:
                raise


def fetch_klines(code, day, interval, request=request_json):
    market = 1 if code.startswith(('5', '6')) else 0
    args = {'secid': f'{market}.{code}', 'klt': interval, 'fqt': 0,
            'beg': day.replace('-', ''), 'end': day.replace('-', ''),
            'fields1': 'f1,f2,f3,f4,f5,f6', 'fields2': 'f51,f52,f53,f54,f55,f56,f57', 'lmt': 120}
    payload = request(f'{ENDPOINT}?{urlencode(args)}')
    data = payload.get('data') if isinstance(payload, dict) and payload.get('rc') == 0 else None
    if not isinstance(data, dict) or str(data.get('code')) != code or str(data.get('market')) != str(market):
        raise ValueError('返回证券或市场不匹配，或源无数据')
    entries = data.get('klines')
    if not isinstance(entries, list) or not all(isinstance(v, str) for v in entries):
        raise ValueError('行情列表格式错误')
    return [item.split(',') for item in entries]


def collect(store, etfs, day, request=request_json):
    results = []
    now = datetime.now(timezone(timedelta(hours=8)))
    if day > now.date().isoformat() or (day == now.date().isoformat() and now.hour < 15):
        raise ValueError('仅采集北京时间已收盘日期')
    for code in etfs:
        minutes, daily, errors = [], [], []
        for interval in (5, 101):
            try:
                raw = fetch_klines(code, day, interval, request)
                if interval == 5:
                    minutes = [dict(datetime=t, open=o, close=c, high=h, low=l,
                                    shares=number(v)*100, amount=a) for t,o,c,h,l,v,a in raw]
                    if not minutes:
                        raise ValueError('没有请求日的分钟记录')
                else:
                    if len(raw) != 1 or len(raw[0]) != 7 or raw[0][0] != day:
                        raise ValueError('没有唯一且匹配请求日的日线')
                    _, o, c, h, l, v, a = raw[0]
                    o, c, h, l = [number(x, positive=True, cap=1e6) for x in (o, c, h, l)]
                    shares, amount = number(v) * 100, number(a)
                    if (not l <= min(o, c) <= max(o, c) <= h or
                        not max(0, shares-100)*max(0, l-.001) <= amount <= (shares+100)*(h+.001)):
                        raise ValueError('日线价格、成交量及成交额不相容')
                    daily = [amount]
            except (ValueError, TypeError, OSError, HTTPException, URLError) as exc:
                errors.append(f'{"5 分钟" if interval == 5 else "日线"}: {type(exc).__name__}: {exc}')
        results.append(store.record(PROVIDER, code, day, SOURCE, rows=minutes,
                                    daily=daily[0] if daily else None, error='；'.join(errors)))
    return results


def main():
    parser = ArgumentParser(description='本地研究台分时采集与导入')
    parser.add_argument('--db', type=Path, default=ROOT / 'stock-research.sqlite3')
    parser.add_argument('--config', type=Path)
    parser.add_argument('--replace-partial', action='store_true')
    sub = parser.add_subparsers(dest='command', required=True)
    sub.add_parser('collect').add_argument('--date', required=True)
    sub.add_parser('import-csv').add_argument('path', type=Path)
    sub.add_parser('import-shares').add_argument('path', type=Path)
    args = parser.parse_args()
    try:
        store = FlowStore(args.db)
        if args.command == 'collect':
            result = collect(store, config(args.config)['etfs'], iso_day(args.date))
        elif args.command == 'import-csv':
            result = import_minutes(store, args.path)
        else:
            print(json.dumps({'rows': import_shares(store, args.path)}))
            return 0
    except (ValueError, TypeError, KeyError, OSError) as exc:
        parser.exit(2, f'{exc}\n')
    for report in result:
        print(json.dumps(report, ensure_ascii=False))
    return 0 if all(r['status'] == 'complete' for r in result) else 1


if __name__ == '__main__':
    raise SystemExit(main())
