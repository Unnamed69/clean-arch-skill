import os
DB=os.environ["DB"]
def handler(request):
    return request.app.state.pool
