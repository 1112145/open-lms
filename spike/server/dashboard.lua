request = function() return wrk.format("GET", "/api/users/" .. math.random(1, 10000) .. "/dashboard") end
