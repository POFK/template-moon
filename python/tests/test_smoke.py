import pytest


@pytest.mark.fast
@pytest.mark.smoke
@pytest.mark.stable
def test_import():
    import {{name}}

    print({{name}})
