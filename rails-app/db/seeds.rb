# Synthetic users for the demo. Tokens are fixed so the harness and facade can use them.
west = DealerRegion.find_or_create_by!(code: "west") { |r| r.name = "West (CA, WA)" }
east = DealerRegion.find_or_create_by!(code: "east") { |r| r.name = "East (FL, ON)" }

[
  [west, "maya.okafor@registrar.example", "Maya Okafor", "west-dealer-token-0001", "dealer_staff"],
  [west, "lars.whitfield@registrar.example", "Lars Whitfield", "west-dealer-token-0002", "dealer_staff"],
  [west, "facade-west@registrar.example", "Facade (west)", "west-facade-token-0001", "service"],
  [east, "priya.castellano@registrar.example", "Priya Castellano", "east-dealer-token-0001", "dealer_staff"],
  [east, "tomas.reyes-baird@registrar.example", "Tomas Reyes-Baird", "east-dealer-token-0002", "dealer_staff"],
  [east, "facade-east@registrar.example", "Facade (east)", "east-facade-token-0001", "service"]
].each do |region, email, name, token, role|
  User.find_or_create_by!(email: email) do |u|
    u.dealer_region = region
    u.name = name
    u.api_token = token
    u.role = role
  end
end
