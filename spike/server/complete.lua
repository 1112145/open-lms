request = function()
  local u, c = math.random(1, 10000), math.random(1, 200)
  return wrk.format("PUT", "/api/users/" .. u .. "/courses/" .. c .. "/lessons/" .. ((c - 1) * 20 + math.random(1, 20)) .. "/complete")
end
