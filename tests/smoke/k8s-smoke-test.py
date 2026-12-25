import requests
requests.packages.urllib3.disable_warnings() 

from faker import Faker

fake = Faker()

def test_services():
    # Create account and get auth token
    user = {"email": fake.email(), "password": fake.password()}
    r = requests.post("https://api.o11y.local/auth/register",json=user, verify=False)
    r.raise_for_status()
    jwt = r.json()['token']

    # Create a short-link and assert it redirects correctly
    url = fake.url()
    r = requests.post("https://api.o11y.local/short/", json={"url":url}, headers={"Authorization": f"Bearer {jwt}"}, verify=False)
    r.raise_for_status()
    short_url = r.json()['short_url']
    r = requests.get(f"https://api.o11y.local/short/s/{short_url}", headers={"Authorization": f"Bearer {jwt}"}, verify=False, allow_redirects=False)
    assert r.status_code == 301
    assert r.headers.get("location") == url
    r = requests.get(f"https://o11y.local/", verify=False)
    r.raise_for_status()

def test_tools():
    r = requests.get("https://o11y.local/grafana", verify=False)
    r.raise_for_status()
    r = requests.get("https://o11y.local/prometheus", verify=False)
    r.raise_for_status()

if __name__ == '__main__':
    test_services()
    test_tools()
    print("Smoke tests OK !")